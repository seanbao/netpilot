import 'dart:async';

import 'package:flutter/foundation.dart' show ValueListenable;
import 'package:flutter/material.dart';

import '../app_scope/app_launcher_icon.dart';

import '../activity/access_path_map.dart';
import '../activity/target_diagnosis.dart';
import '../activity/target_evidence_presentation.dart';
import '../activity/target_recent_result.dart';
import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/models/diagnostic_models.dart';
import '../bridge/models/runtime_models.dart';
import '../bridge/models/tunnel_models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import '../diagnostics/value_formatters.dart';
import 'home_network_scene.dart';
import 'home_route_evidence.dart';

typedef HomeNodeInspection = ({
  HomeNetworkNode node,
  List<HomeNetworkConnection> connections,
  RuntimeNodeTrafficView? sessionTraffic,
});

const homeNetworkInspectionCloseSemanticsIdentifier =
    'netpilot.home.network_inspection.close';

String homeNetworkPath(BuildContext context, HomeNetworkConnection line) =>
    _routePath(context,
        line.direct && line.hops.isEmpty ? const ['DIRECT'] : line.hops);

String _routePath(BuildContext context, Iterable<String> hops) =>
    hops.map((name) {
      return name.toUpperCase() == 'DIRECT'
          ? targetText(context, '直连', 'Direct')
          : name;
    }).join(' → ');

String? homeOriginalRoute(BuildContext context, HomeNetworkConnection line) {
  final decision = line.observation.routeDecision;
  if (decision == null || decision.originalAdapter.isEmpty) return null;
  return _routePath(context, [
    decision.originalAdapter,
    if (decision.originalLeaf.isNotEmpty &&
        decision.originalLeaf != decision.originalAdapter)
      decision.originalLeaf,
  ]);
}

String? homeNetworkRouteComparison(
    BuildContext context, HomeNetworkConnection line) {
  if (line.observation.routeSource != RuntimeRouteSource.netpilot) return null;
  final decision = line.observation.routeDecision;
  final chosen = line.hops.lastOrNull;
  if (decision == null || decision.originalAdapter.isEmpty || chosen == null) {
    return null;
  }
  return _routePath(context, [
    decision.originalLeaf.isEmpty
        ? decision.originalAdapter
        : decision.originalLeaf,
    chosen,
  ]);
}

class HomeConnectionAppFilter {
  const HomeConnectionAppFilter(this.owner, this.epoch);

  final AndroidConnectionOwnerView owner;
  final String epoch;

  bool matches(
      HomeNetworkConnection line, LiveConnectionTelemetrySnapshot? sample) {
    if (sample == null || sample.producerEpoch != epoch) return false;
    final candidate = sample.ownerFor(line.observation);
    if (candidate == null) return false;
    return owner.packageName != null
        ? candidate.packageName == owner.packageName
        : candidate.uid == owner.uid && candidate.label == owner.label;
  }

  Widget chip(BuildContext context, VoidCallback clear) => InputChip(
        key: const Key('live-connections-app-filter'),
        avatar: const Icon(Icons.apps_rounded, size: 16),
        label: Text(owner.label ?? owner.packageName!),
        tooltip: owner.packageName,
        onDeleted: clear,
        deleteButtonTooltipMessage:
            targetText(context, '清除应用筛选', 'Clear app filter'),
      );
}

/// The monitor refreshes observedAt on open sockets. Showing that as the
/// selection time would make an old path look like a new routing decision.
(String, String)? homeConnectionTime(
    BuildContext context, RuntimeObservationView flow) {
  String text(String zh, String en) => targetText(context, zh, en);
  if (flow.createdAt <= 0 ||
      (flow.observedAt > 0 && flow.createdAt > flow.observedAt) ||
      (flow.closedAt > 0 && flow.createdAt > flow.closedAt)) {
    return flow.lastEventAt > 0
        ? (
            text('观测时间', 'Observed'),
            formatUnixTimestampMinute(flow.lastEventAt)
          )
        : null;
  }
  final sec = (flow.createdAt % 60).toString().padLeft(2, '0');
  final stamp = '${formatUnixTimestampMinute(flow.createdAt)}:$sec';
  return (text('建立时间', 'Opened'), stamp);
}

String? homeTlsRaceSkipLabel(BuildContext context, RuntimeTlsRaceSkip? skip) {
  String text(String zh, String en) => targetText(context, zh, en);
  return switch (skip) {
    RuntimeTlsRaceSkip.disabled =>
      text('未启用并行握手', 'Parallel handshakes disabled'),
    RuntimeTlsRaceSkip.noStandby => text('无可竞速的备选', 'No eligible standby'),
    RuntimeTlsRaceSkip.serialPlan => text('按顺序尝试线路', 'Serial attempts'),
    RuntimeTlsRaceSkip.transferActive =>
      text('正在测量下载速度', 'Measuring download speed'),
    RuntimeTlsRaceSkip.measuredLead =>
      text('已有实测领先线路', 'Recent leader on record'),
    RuntimeTlsRaceSkip.unsupportedPath =>
      text('线路不支持并行握手', 'Route cannot race handshakes'),
    RuntimeTlsRaceSkip.nonTls =>
      text('首包未见 TLS 握手', 'No TLS handshake in first packet'),
    RuntimeTlsRaceSkip.incomplete =>
      text('未及时收到完整握手', 'Incomplete handshake at inspection'),
    RuntimeTlsRaceSkip.unsupportedHello =>
      text('此握手不适合并行比较', 'Handshake unsuitable for a race'),
    RuntimeTlsRaceSkip.trailingData =>
      text('握手后已有数据', 'Data already follows handshake'),
    RuntimeTlsRaceSkip.primaryReady =>
      text('备选启动前首选已响应', 'Primary replied before standby started'),
    null => null,
  };
}

/// Candidate membership describes one selection window. Only an overlapping
/// TLS receipt can establish that two paths actually competed.
String? homeSelectionEvidence(BuildContext context, HomeNetworkConnection line,
    {bool compact = false}) {
  final flow = line.observation;
  final review = flow.routeDecision?.review;
  String text(String zh, String en) => targetText(context, zh, en);
  if (flow.routeSource == RuntimeRouteSource.unknown) return null;
  if (review == null) {
    if (flow.routeSource == RuntimeRouteSource.yaml &&
        flow.routeDecision?.originalAdapter.isNotEmpty == true) {
      return text('按配置转发，未记录比较过程', 'Configured route · no comparison recorded');
    }
    return null;
  }
  final count = review.count;
  final candidateCount =
      text('$count 条候选', count == 1 ? '1 candidate' : '$count candidates');
  final family = review.directMissingIpVersion;
  final scope = review.directCandidate
      ? text('含直连', 'incl. direct')
      : family != 0
          ? text('当时网络无 IPv$family 直连', 'No direct IPv$family on that network')
          : text('无直连', 'no direct');
  if (review.basis == RuntimeSelectionBasis.tlsRace) {
    final us = review.serverHelloUs;
    final latency = us == 0
        ? ''
        : us < 100
            ? ' · <0.1 ms'
            : ' · ${(us / 1000).toStringAsFixed(us < 100000 ? 1 : 0)} ms';
    final result = switch ((review.directRaced, line.direct)) {
      (false, false) => text('代理间竞速', 'Proxy race'),
      (true, true) => text('直连先响应', 'Direct replied first'),
      (true, false) when line.hops.isNotEmpty =>
        text('代理先于直连响应', 'Proxy replied before direct'),
      _ => text('已竞速，胜出线路未确认', 'Race recorded · winner unknown'),
    };
    final headline = 'TLS · $result$latency';
    if (compact && family != 0) return '$result · $scope';
    return compact ? headline : '$headline\n$candidateCount · $scope';
  }
  final detail = review.detail;
  final gap = review.priorDeliveryGapMs;
  final previous = gap > 0 ? text('历史耗时差 $gap ms', 'Past gap $gap ms') : null;
  final explanation = switch (detail) {
    RuntimeSelectionDetail.cold => text('暂无可用记录，先用原路', 'No usable history yet'),
    RuntimeSelectionDetail.learning =>
      text('继续观察原路', 'Observing original route'),
    RuntimeSelectionDetail.waiting =>
      text('等待上次试路结果', 'Waiting for trial result'),
    RuntimeSelectionDetail.cooldown => text('备选线路暂缓重试', 'Pausing retries'),
    RuntimeSelectionDetail.budget => text('本轮试路次数已用完', 'Trial limit reached'),
    RuntimeSelectionDetail.window =>
      text('本轮剩余时间不足', 'Too little time for a trial'),
    RuntimeSelectionDetail.opening =>
      text('原路仍在等，试用另一条', 'Original still pending · trying another route'),
    RuntimeSelectionDetail.earlyReview =>
      text('多条连接等待中，提前试路', 'Parallel requests pending · early trial'),
    RuntimeSelectionDetail.discovery =>
      text('首次试用这条线路', 'First trial on this route'),
    RuntimeSelectionDetail.confirmation =>
      text('复测备选线路', 'Checking a previous trial'),
    RuntimeSelectionDetail.recheck =>
      text('重新比较线路', 'Rechecking route quality'),
    RuntimeSelectionDetail.batchWait =>
      text('同批试路已达上限', 'Batch trial limit reached'),
    RuntimeSelectionDetail.costGuard => compact
        ? text('试路收益不明确', 'Uncertain benefit')
        : text('备选优势不足，暂缓试路', 'Trial deferred · no clear advantage'),
    RuntimeSelectionDetail.tcpConnectRace =>
      text('并行建连，采用先就绪的线路', 'TCP · First route ready'),
    RuntimeSelectionDetail.shortPair =>
      text('参考该目标的两路比较', 'Previous comparison for this destination'),
    RuntimeSelectionDetail.interactive =>
      text('参考最近交互表现', 'Recent interaction timings'),
    RuntimeSelectionDetail.segments =>
      text('按前 512 KiB 到达时间比较', 'Compared time to 512 KiB'),
    RuntimeSelectionDetail.historyPaused =>
      text('近期响应变慢，暂停复用', 'Slower replies · history paused'),
    RuntimeSelectionDetail.historyExpired =>
      text('历史结果已过期，等待新样本', 'Past result due for review'),
    RuntimeSelectionDetail.historyContext =>
      text('选路条件已变，暂不复用', 'Route conditions changed'),
    RuntimeSelectionDetail.recent => text('参考近期收发', 'Recent transfers'),
    RuntimeSelectionDetail.history => gap > 0
        ? text('参考历史收发', 'Past transfers')
        : text('参考近期线路表现', 'Recent route performance'),
    RuntimeSelectionDetail.service =>
      text('参考同服务表现，提前试路', 'Earlier trial based on related hosts'),
    RuntimeSelectionDetail.stalled =>
      review.basis == RuntimeSelectionBasis.exploration
          ? text('上次等待过久，本次试用其他线路', 'Long wait earlier · trying an alternative')
          : text('此前响应较慢，参考后续收发选路', 'Chose by delivery after a slow response'),
    RuntimeSelectionDetail.bulk => text('记录传输速度', 'Measuring throughput'),
    RuntimeSelectionDetail.datagram => text('UDP 沿用原路', 'Original UDP route'),
    RuntimeSelectionDetail.quicTrial =>
      text('QUIC 试用另一条线路', 'QUIC route trial'),
    RuntimeSelectionDetail.quicRecovery =>
      text('QUIC 等待后试用备用线路', 'QUIC retry after a stall'),
    RuntimeSelectionDetail.quicComparison =>
      text('参考 QUIC 收发耗时', 'Previous QUIC response times'),
    null => null,
  };
  final title = explanation ??
      switch (review.basis) {
        RuntimeSelectionBasis.original => text('原线路优先', 'Original preferred'),
        RuntimeSelectionBasis.onlyEligible =>
          text('仅一条符合条件', 'One eligible path'),
        RuntimeSelectionBasis.ranked => text('按综合评分选线', 'Selected by score'),
        RuntimeSelectionBasis.stable => text('沿用已有线路', 'Kept previous route'),
        RuntimeSelectionBasis.collecting =>
          text('测量下载基准', 'Measuring baseline'),
        RuntimeSelectionBasis.trialEnded =>
          text('试用结束，回到基准线路', 'Trial ended, back to baseline'),
        RuntimeSelectionBasis.transferRetained =>
          text('下载对比后保留基准线路', 'Kept download baseline'),
        RuntimeSelectionBasis.fallback => text('备用线路接管', 'Fallback'),
        RuntimeSelectionBasis.exploration => text('试用候选线路', 'Trial route'),
        RuntimeSelectionBasis.transfer => text('按传输表现选线', 'Transfer history'),
        RuntimeSelectionBasis.fixed => text('遵循固定规则', 'Fixed by rule'),
        _ => text('已参与选路', 'Smart routing applied'),
      };
  // Report the gate recorded for this flow. Do not infer a protocol from a
  // port or infer a winner from the presence of a candidate.
  final why = homeTlsRaceSkipLabel(context, review.tlsRaceSkip);
  if (detail == RuntimeSelectionDetail.tcpConnectRace) {
    // TCP setup has no TLS participation receipt or usable timing gap.
    return compact ? title : '$title\n$candidateCount · $scope';
  }
  if (explanation != null) {
    final headline = previous == null ? title : '$title · $previous';
    final contextLine = <String>[
      if (!compact) candidateCount,
      scope,
      if (why != null) why,
    ].join(' · ');
    // A reason can describe a trial or evidence from an earlier visit.
    // It cannot establish the result of today's business request.
    if (compact &&
        family == 0 &&
        why == null &&
        (previous != null ||
            detail?.deferredTrial == true ||
            detail?.heldHistory == true ||
            detail == RuntimeSelectionDetail.segments ||
            detail == RuntimeSelectionDetail.interactive)) {
      return headline;
    }
    return '$headline\n$contextLine';
  }
  if (why != null || review.directCandidate && !line.direct) {
    final mode = flow.network.toLowerCase() == 'udp'
        ? text('UDP 单路', 'Single UDP path')
        : why == null
            ? text('未记录竞速', 'No race recorded')
            : text('本次未竞速', 'No race');
    final summary = compact
        ? '$title · $scope · $mode'
        : '$title · $mode\n$candidateCount · $scope';
    final withReason = why == null ? summary : '$summary · $why';
    // Use the recorded lifetime, never wall-clock age of a stale snapshot.
    final held = flow.network.toLowerCase() == 'tcp' &&
        !line.direct &&
        review.directCandidate &&
        flow.active &&
        flow.closedAt <= 0 &&
        flow.createdAt > 0 &&
        flow.observedAt - flow.createdAt >= 60 &&
        review.basis != RuntimeSelectionBasis.fixed;
    if (!held) return withReason;
    final next = text('现有连接保持出口，新连接再选路',
        'This connection keeps its route. New ones are evaluated again.');
    return '$withReason\n$next';
  }
  return compact ? '$title · $scope' : '$title\n$candidateCount · $scope';
}

String? homeRouteReason(BuildContext context, HomeNetworkConnection line) =>
    homeSelectionEvidence(context, line) ??
    switch (line.observation.routeDecision?.reason) {
      RuntimeRouteChangeReason.fallback => targetText(
          context,
          '首选线路未能连通，NetPilot 已切到备用线路。',
          'The first path could not connect. This connection used a backup.'),
      RuntimeRouteChangeReason.transferComparison => targetText(
          context,
          'NetPilot 根据这个目标的传输记录选了这条线路。',
          'NetPilot chose this path after comparing transfer records for this destination.'),
      RuntimeRouteChangeReason.trial => targetText(
          context,
          'NetPilot 为这次连接试用了获准线路，效果待确认。',
          'This connection used an approved trial path.'),
      RuntimeRouteChangeReason.unknown
          when line.observation.routeDecision!.grantSha256.isNotEmpty =>
        targetText(context, 'NetPilot 按这条连接的换线授权选择了当前线路。',
            'NetPilot selected this path under the routing permission for this connection.'),
      _ => null,
    };

String homeNetworkRouteReasonLabel(
    BuildContext context, RuntimeRouteChangeReason? reason) {
  final (zh, en) = switch (reason) {
    RuntimeRouteChangeReason.fallback => ('备用接管', 'Backup path'),
    RuntimeRouteChangeReason.transferComparison => (
        '根据传输记录选线',
        'Selected using transfer history'
      ),
    RuntimeRouteChangeReason.trial => ('获准试用', 'Approved trial'),
    _ => ('智能选线', 'Smart routes'),
  };
  return targetText(context, zh, en);
}

({String label, bool technical}) homeNetworkNodeTag(
    BuildContext context, HomeNetworkNode node) {
  if (node.kind == HomeNetworkNodeKind.group) {
    return (label: targetText(context, '策略组', 'Proxy group'), technical: false);
  }
  final protocol = node.protocol.trim();
  if (protocol.isEmpty) {
    return node.kind == HomeNetworkNodeKind.observedExit
        ? (
            label: targetText(context, '观测出口', 'Observed exit'),
            technical: false
          )
        : (label: targetText(context, '代理节点', 'Proxy node'), technical: false);
  }
  return (
    label: switch (protocol.toLowerCase()) {
      'hysteria2' || 'hy2' => 'HY2',
      'shadowsocks' || 'ss' => 'SS',
      'shadowsocksr' || 'ssr' => 'SSR',
      _ => protocol.toUpperCase(),
    },
    technical: true,
  );
}

AccessMapLineReadings homeInlineLineReadings(
    BuildContext context, HomeNetworkConnection line,
    {RuntimeNodeTrafficView? traffic}) {
  final flow = line.observation;
  final sample = line.transfer;
  final changed = flow.routeSource == RuntimeRouteSource.netpilot;
  return (
    sent: formatByteCount(traffic?.upload ?? flow.uploadBytes),
    received: formatByteCount(traffic?.download ?? flow.downloadBytes),
    facts: [
      if (changed) ...[
        if (homeOriginalRoute(context, line) case final route?)
          '${targetText(context, '原配置出口', 'Original route')} · $route',
        if (homeRouteReason(context, line) case final reason?) reason,
      ],
      if (!changed)
        if (homeSelectionEvidence(context, line) case final evidence?) evidence,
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
      '${targetText(context, '平均下载', 'Mean download')}  ${homeNetworkTransferRate(sample.averageDownloadBytesPerSecond)}',
      '${targetText(context, '实测最高下载', 'Highest measured download')}  ${homeNetworkTransferRate(sample.peakDownloadBytesPerSecond)}',
    ];

String homeNetworkTransferRate(double bytesPerSecond) {
  final bitsPerSecond = bytesPerSecond * 8;
  return bitsPerSecond > 0 && bitsPerSecond < 1
      ? '${bitsPerSecond.toStringAsPrecision(2)} bps'
      : formatThroughputBps(bitsPerSecond.round());
}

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
  BoxConstraints? constraints,
  String? barrierLabel,
  Color? backgroundColor,
  bool waitForDismissal = false,
}) async {
  final controls = ConnectionControlsScope.maybeOf(context);
  ModalRoute<dynamic>? sheet;
  final palette = Theme.of(context).colorScheme;
  final dark = palette.brightness == Brightness.dark;
  final fill = backgroundColor ?? (dark ? palette.surface : Colors.white);
  final border =
      BorderSide(color: dark ? palette.outlineVariant : NetPilotTheme.hairline);
  final desktop = context
          .getInheritedWidgetOfExactType<AppStringsScope>()
          ?.strings
          .isDesktop ??
      false;
  if (desktop) {
    final result = await showDialog<T>(
      context: context,
      useRootNavigator: false,
      barrierLabel: barrierLabel,
      animationStyle: ExperienceMotion.inspection(context) == Duration.zero
          ? AnimationStyle.noAnimation
          : null,
      builder: (context) {
        if (waitForDismissal) sheet = ModalRoute.of(context);
        return Dialog(
          insetPadding:
              const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
          constraints: constraints ?? const BoxConstraints(maxWidth: 720),
          backgroundColor: fill,
          shape: RoundedRectangleBorder(
            side: border,
            borderRadius: BorderRadius.circular(20),
          ),
          clipBehavior: Clip.antiAlias,
          child: Padding(
            padding: const EdgeInsets.only(top: 12),
            child: connectionAwareBottomSheet(context,
                controlsBuilder: controls, child: builder(context)),
          ),
        );
      },
    );
    if (result != null && waitForDismissal) await sheet?.completed;
    return result;
  }
  final result = await showModalBottomSheet<T>(
    context: context,
    barrierLabel: barrierLabel,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: false,
    constraints: constraints,
    backgroundColor: fill,
    shape: RoundedRectangleBorder(
      borderRadius: const BorderRadius.vertical(top: Radius.circular(20)),
      side: border,
    ),
    sheetAnimationStyle: ExperienceMotion.inspection(context) == Duration.zero
        ? AnimationStyle.noAnimation
        : null,
    builder: (context) {
      if (waitForDismissal) sheet = ModalRoute.of(context);
      return Column(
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
      );
    },
  );
  if (result != null && waitForDismissal) await sheet?.completed;
  return result;
}

Future<void> showAutopilotImpactSheet(
  BuildContext context, {
  required List<HomeNetworkConnection> rerouted,
  required int fallbackCount,
  required int comparisonCount,
  int? sessionReroutes,
  Widget? winsLink,
  required ValueChanged<HomeNetworkConnection> onOpenLine,
}) async {
  final line = await showHomeNetworkInspectionSheet<HomeNetworkConnection>(
    context,
    constraints: const BoxConstraints(maxWidth: 760),
    builder: (context) => SafeArea(
      top: false,
      child: SheetListLayout(
        header: Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 10),
          child: HomeNetworkInspectionHeader(
            icon: Icons.insights_rounded,
            title: targetText(context, 'NetPilot 选线记录', 'NetPilot routes'),
            subtitle: targetText(context, '本次连接期间的选线原因与实际出口',
                'Recent reroutes retained for this session'),
            closeLabel:
                targetText(context, '关闭选线记录', 'Close rerouting records'),
          ),
        ),
        shrinkWrap: rerouted.length <= compactSheetListLimit,
        preferredHeight: MediaQuery.sizeOf(context).height * .72,
        builder: (shrinkWrap) => ListView.builder(
          shrinkWrap: shrinkWrap,
          padding: const EdgeInsets.fromLTRB(16, 2, 16, 16),
          itemCount: rerouted.length + 1 + (winsLink == null ? 0 : 1),
          itemBuilder: (context, index) {
            if (index == 0) {
              return _ImpactSummary(
                reroutedCount: sessionReroutes ?? rerouted.length,
                fallbackCount: fallbackCount,
                comparisonCount: comparisonCount,
              );
            }
            if (index > rerouted.length) return winsLink!;
            final line = rerouted[index - 1];
            return Padding(
              padding: const EdgeInsets.only(top: 8),
              child: _ImpactConnectionCard(
                line: line,
                onTap: () => Navigator.pop(context, line),
              ),
            );
          },
        ),
      ),
    ),
  );
  if (context.mounted && line != null) onOpenLine(line);
}

class _ImpactSummary extends StatelessWidget {
  const _ImpactSummary({
    required this.reroutedCount,
    required this.fallbackCount,
    required this.comparisonCount,
  });

  final int reroutedCount, fallbackCount, comparisonCount;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final metrics = [
      (text('智能选线', 'Smart routes'), reroutedCount, ExperienceTone.action),
      (text('备用接管', 'Backup routes'), fallbackCount, ExperienceTone.neutral),
      (
        text('根据传输记录选线', 'Selected using transfer history'),
        comparisonCount,
        ExperienceTone.neutral
      ),
    ];
    final tiles = [
      for (final (label, count, tone) in metrics)
        ExperienceSection(
          tone: tone,
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          child: Semantics(
            label: label,
            value: '$count',
            excludeSemantics: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('$count',
                    style: theme.textTheme.titleLarge?.copyWith(
                      fontFamily: 'monospace',
                      fontWeight: FontWeight.w800,
                      color: tone == ExperienceTone.action
                          ? theme.colorScheme.primary
                          : theme.colorScheme.onSurface,
                    )),
                Text(label,
                    style: theme.textTheme.labelMedium
                        ?.copyWith(color: NetPilotTheme.graphMuted)),
              ],
            ),
          ),
        ),
    ];
    return LayoutBuilder(builder: (context, constraints) {
      final inline = constraints.maxWidth >=
          308 * MediaQuery.textScalerOf(context).scale(1);
      if (inline) {
        return IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (index, tile) in tiles.indexed) ...[
                if (index > 0) const SizedBox(width: 8),
                Expanded(child: tile),
              ],
            ],
          ),
        );
      }
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final (index, tile) in tiles.indexed) ...[
            if (index > 0) const SizedBox(height: 6),
            tile,
          ],
        ],
      );
    });
  }
}

class _ImpactConnectionCard extends StatelessWidget {
  const _ImpactConnectionCard({required this.line, required this.onTap});

  final HomeNetworkConnection line;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context).textTheme;
    final caption = theme.labelSmall?.copyWith(color: NetPilotTheme.graphMuted);
    final reading = theme.bodyMedium?.copyWith(
        fontFamily: 'monospace',
        fontWeight: FontWeight.w700,
        color: NetPilotTheme.engineNavy);
    final reason = line.observation.routeDecision?.reason;
    final actualRoute = homeNetworkPath(context, line);
    final original = homeOriginalRoute(context, line);
    final missing = text('未记录', 'Unrecorded');

    Widget route(String label, String value) => Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: caption),
            Text(value, style: reading),
          ],
        );
    final before = route(text('原配置出口', 'Original route'), original ?? missing);
    final after = route(text('实际出口', 'Actual exit'),
        actualRoute.isEmpty ? missing : actualRoute);

    return ExperienceSection(
      child: MergeSemantics(
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(children: [
                  Expanded(
                    child: Wrap(
                      spacing: 8,
                      runSpacing: 4,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Text(targetEndpoint(line.target), style: reading),
                        ExperienceStatusPill(
                          label: reason == null ||
                                  reason == RuntimeRouteChangeReason.unknown
                              ? text('原因待确认', 'Reason unconfirmed')
                              : homeNetworkRouteReasonLabel(context, reason),
                          tone: switch (reason) {
                            RuntimeRouteChangeReason.fallback =>
                              ExperienceTone.caution,
                            RuntimeRouteChangeReason.transferComparison =>
                              ExperienceTone.action,
                            _ => ExperienceTone.neutral,
                          },
                          maxLines: 3,
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 6),
                  const Icon(Icons.chevron_right_rounded,
                      color: NetPilotTheme.brand, size: 20),
                ]),
                const SizedBox(height: 8),
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: NetPilotTheme.fieldSurface,
                    border: Border.all(color: NetPilotTheme.hairline),
                    borderRadius: BorderRadius.circular(NetPilotRadii.control),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(8),
                    child: LayoutBuilder(builder: (context, constraints) {
                      final inline = constraints.maxWidth >=
                          248 * MediaQuery.textScalerOf(context).scale(1);
                      if (inline) {
                        return Row(
                          children: [
                            Expanded(child: before),
                            const Padding(
                              padding: EdgeInsets.symmetric(horizontal: 8),
                              child: Icon(Icons.arrow_forward_rounded,
                                  size: 16, color: NetPilotTheme.brand),
                            ),
                            Expanded(child: after),
                          ],
                        );
                      }
                      return Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          before,
                          const Padding(
                            padding: EdgeInsets.symmetric(vertical: 4),
                            child: Icon(Icons.arrow_downward_rounded,
                                size: 16, color: NetPilotTheme.brand),
                          ),
                          after,
                        ],
                      );
                    }),
                  ),
                ),
                if (line.transfer case final transfer?) ...[
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 16,
                    runSpacing: 4,
                    children: [
                      route(
                          text('平均下载', 'Average download'),
                          homeNetworkTransferRate(
                              transfer.averageDownloadBytesPerSecond)),
                      route(
                          text('峰值下载', 'Peak download'),
                          homeNetworkTransferRate(
                              transfer.peakDownloadBytesPerSecond)),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

Future<void> showHomeLineDetails(
  BuildContext context,
  HomeNetworkConnection line, {
  ValueChanged<TargetIdentityView>? onOpen,
  ValueChanged<TargetIdentityView>? onCheck,
  ValueChanged<TargetIdentityView>? onAdjustRouting,
  ValueChanged<HomeNetworkConnection>? onRestoreRouting,
  AndroidConnectionOwnerView? appOwner,
  RuntimeNodeTrafficView? traffic,
  ValueChanged<String>? onManageAppScope,
  VoidCallback? onFilterByApp,
  AppLauncherIconLoader? loadAppIcon,
  Future<bool> Function()? onCloseConnection,
}) =>
    showHomeNetworkInspectionSheet<void>(
      context,
      builder: (context) => SafeArea(
        top: false,
        child: SizedBox(
          height: MediaQuery.sizeOf(context).height * .72,
          child: HomeLineDetails(
            line: line,
            appOwner: appOwner,
            traffic: traffic,
            onManageAppScope: onManageAppScope,
            onFilterByApp: onFilterByApp,
            loadAppIcon: loadAppIcon,
            onCloseConnection: onCloseConnection,
            onOpen: onOpen,
            onCheck: onCheck,
            onAdjustRouting: onAdjustRouting,
            onRestoreRouting: onRestoreRouting,
          ),
        ),
      ),
    );

class HomeConnectionOwnerBadge extends StatelessWidget {
  const HomeConnectionOwnerBadge(
      {super.key, required this.owner, this.loadAppIcon, this.iconSize = 24});

  final AndroidConnectionOwnerView owner;
  final AppLauncherIconLoader? loadAppIcon;
  final double iconSize;

  @override
  Widget build(BuildContext context) {
    final name = owner.label ?? owner.packageName ?? 'UID ${owner.uid}';
    final package = owner.packageName;
    return Tooltip(
      message:
          package == null || owner.label == null ? name : '$name · $package',
      child: loadAppIcon == null
          ? ExperienceStatusPill(
              label: name,
              icon: Icons.apps_rounded,
              monospace: owner.label == null)
          : Row(mainAxisSize: MainAxisSize.min, children: [
              AppLauncherIcon(
                  packageName: package,
                  uid: owner.uid,
                  size: iconSize,
                  load: loadAppIcon),
              const SizedBox(width: 6),
              Flexible(
                  child: ExperienceStatusPill(
                      label: name, monospace: owner.label == null)),
            ]),
    );
  }
}

class HomeLineDetails extends StatelessWidget {
  const HomeLineDetails(
      {super.key,
      this.routeTrail,
      required this.line,
      this.inPane = false,
      this.onBack,
      this.onLocate,
      this.appOwner,
      RuntimeNodeTrafficView? traffic,
      this.liveTelemetry,
      this.onManageAppScope,
      this.onFilterByApp,
      this.loadAppIcon,
      this.onCloseConnection,
      this.onOpen,
      this.onCheck,
      this.onAdjustRouting,
      this.onRestoreRouting,
      this.haptics = const NetPilotHaptics()})
      : _traffic = traffic;

  final HomeNetworkConnection line;
  final Widget? routeTrail;
  final bool inPane;
  final VoidCallback? onBack;
  final VoidCallback? onLocate;
  final AndroidConnectionOwnerView? appOwner;
  final RuntimeNodeTrafficView? _traffic;
  final ValueListenable<LiveConnectionTelemetrySnapshot?>? liveTelemetry;
  RuntimeNodeTrafficView? get traffic => liveTelemetry == null
      ? _traffic
      : liveTelemetry!.value?.countersFor(line.observation);

  Widget _withTraffic(Widget Function(RuntimeNodeTrafficView?) build) {
    final source = liveTelemetry;
    if (source == null) return build(_traffic);
    return ValueListenableBuilder(
        valueListenable: source,
        builder: (_, sample, __) =>
            build(sample?.countersFor(line.observation)));
  }

  final ValueChanged<String>? onManageAppScope;
  final VoidCallback? onFilterByApp;
  final AppLauncherIconLoader? loadAppIcon;
  final Future<bool> Function()? onCloseConnection;
  final ValueChanged<TargetIdentityView>? onOpen, onCheck, onAdjustRouting;
  final ValueChanged<HomeNetworkConnection>? onRestoreRouting;
  final NetPilotHaptics haptics;

  @override
  Widget build(BuildContext context) {
    final target = line.target;
    final endpoint = targetEndpoint(target);
    final evidence = homeSelectionEvidence(context, line);
    final owner = appOwner;
    final package = owner?.packageName;
    final rerouted =
        line.observation.routeSource == RuntimeRouteSource.netpilot;
    final canRestore = rerouted &&
        onRestoreRouting != null &&
        line.observation.routeDecision?.grantSha256.isNotEmpty == true;
    String text(String zh, String en) => targetText(context, zh, en);
    void open(VoidCallback action) {
      Navigator.of(context).pop();
      action();
    }

    final flow = line.observation;
    final sample = line.transfer;
    final check = onCheck != null && canVerifyObservedTarget(target)
        ? () => open(() => onCheck!(target))
        : null;
    final scope = package != null && onManageAppScope != null
        ? () => open(() => onManageAppScope!(package))
        : null;
    final filter = owner?.packageName != null || owner?.label != null
        ? onFilterByApp
        : null;
    final comparison = homeNetworkRouteComparison(context, line);
    final routeLabel = text('为此目标设置路线', 'Route this destination');
    final recordsLabel = text('查看选路记录', 'View routing records');
    String outcome(RuntimeNodeTrafficView? traffic) =>
        switch (flow.reason.trim().toLowerCase()) {
          'timeout' ||
          'deadline exceeded' =>
            text('本次尝试超时。', 'This attempt timed out.'),
          'connection refused' => text('连接被拒绝。', 'The connection was refused.'),
          'tcp_response_timeout' => text('等待 TLS 首次响应超时。',
              'Timed out waiting for the first TLS response.'),
          _
              when (traffic?.upload ?? flow.uploadBytes) > 0 &&
                  (traffic?.download ?? flow.downloadBytes) == 0 &&
                  !flow.actionableFailure =>
            text('仅记录到发送。单向上报或主动取消也会出现这种情况，暂时无法判断访问结果。',
                'Only sent data was observed. One-way reports and cancellations can look the same. The outcome is unknown.'),
          'pre-connect candidate failed before winner' => text(
              '这条候选线路未能建立连接，其他线路可能已连通。',
              'This candidate failed to connect. Another path may have connected.'),
          _
              when (traffic?.upload ?? flow.uploadBytes) > 0 &&
                  (traffic?.download ?? flow.downloadBytes) > 0 =>
            text('这条连接已收发数据。', 'This connection sent and received data.'),
          _ => text('已记录连接，尚无法确认访问结果。',
              'A connection was observed. Its outcome is unknown.'),
        };
    final canInvestigate = scope != null ||
        check != null ||
        onAdjustRouting != null ||
        onOpen != null;
    final style = OutlinedButton.styleFrom(
        minimumSize: const Size(48, 48), visualDensity: VisualDensity.standard);
    return ScaffoldMessenger(
      child: Scaffold(
        backgroundColor: Colors.transparent,
        resizeToAvoidBottomInset: false,
        body: Builder(
            builder: (context) => ListView(
                  key: ValueKey(('network-line-details', line.id)),
                  primary: false,
                  padding: EdgeInsets.fromLTRB(
                      inPane ? 8 : 20, 0, inPane ? 4 : 20, 20),
                  children: [
                    HomeNetworkInspectionHeader(
                      onBack: onBack,
                      icon: Icons.timeline_rounded,
                      title: text('线路详情', 'Connection details'),
                      closeLabel: inPane
                          ? null
                          : text('关闭线路详情', 'Close connection details'),
                      subtitle: endpoint,
                      monospaceSubtitle: true,
                    ),
                    if (owner != null)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Wrap(
                          spacing: 8,
                          runSpacing: 4,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            HomeConnectionOwnerBadge(
                                owner: owner,
                                loadAppIcon: loadAppIcon,
                                iconSize: 28),
                            if (owner.label != null && package != null)
                              Text(package,
                                  style:
                                      Theme.of(context).textTheme.labelSmall),
                            if (package == null)
                              Text(
                                  text('无法确定唯一应用',
                                      'App could not be identified'),
                                  style:
                                      Theme.of(context).textTheme.labelSmall),
                          ],
                        ),
                      ),
                    const SizedBox(height: 8),
                    if (comparison != null || onLocate != null)
                      Wrap(
                        spacing: 8,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          if (comparison != null)
                            ExperienceStatusPill(
                                label: comparison,
                                tone: ExperienceTone.action,
                                maxLines: 3),
                          if (onLocate != null)
                            TextButton.icon(
                              key: const Key('network-line-locate'),
                              onPressed: onLocate,
                              icon: const Icon(Icons.my_location_rounded,
                                  size: 18),
                              label: Text(text('在线路图中定位', 'Show on map')),
                            ),
                        ],
                      ),
                    TargetDiagnosisCard(
                      routeEvidence: evidence == null
                          ? null
                          : HomeRouteEvidence(
                              key: ValueKey((
                                line.id,
                                line.target,
                                flow.createdAt,
                                flow.provenance?.producerGeneration
                              )),
                              line: line,
                              description: evidence),
                      outcome:
                          _withTraffic((traffic) => Text(outcome(traffic))),
                      exitPath: homeNetworkPath(context, line),
                      throughput: sample == null
                          ? null
                          : '↑ ${homeNetworkTransferRate(sample.averageUploadBytesPerSecond)} · ↓ ${homeNetworkTransferRate(sample.averageDownloadBytesPerSecond)}',
                      checkScope: scope,
                      scopeLabel:
                          text('在应用分流中定位此应用', 'Manage in App VPN scope'),
                      scopeKey: const Key('network-line-app-scope'),
                      checkRules: check,
                      checkKey: const Key('network-line-check'),
                      routingKey: const Key('network-line-adjust-routing'),
                      routingLabel: routeLabel,
                      recordsLabel: recordsLabel,
                      recordsKey: const Key('network-line-target'),
                      reviewRouting: onAdjustRouting == null
                          ? null
                          : () => open(() => onAdjustRouting!(target)),
                      openRecords: onOpen == null
                          ? null
                          : () => open(() => onOpen!(target)),
                      copyTarget: () =>
                          copyTargetEndpoint(context, target, haptics: haptics),
                    ),
                    const SizedBox(height: 8),
                    Wrap(spacing: 8, runSpacing: 4, children: [
                      if (onCloseConnection case final close?)
                        _CloseConnectionButton(
                            onClose: close, inPane: inPane, haptics: haptics),
                      if (filter != null)
                        OutlinedButton.icon(
                          key: const Key('network-line-filter-app'),
                          onPressed: () => open(filter),
                          style: style,
                          icon: const Icon(Icons.filter_alt_outlined),
                          label: Text(text('只看该应用连接', 'Filter by this app')),
                        ),
                      if (onAdjustRouting != null &&
                          (scope != null || check != null))
                        OutlinedButton.icon(
                          key: const Key('network-line-adjust-routing'),
                          onPressed: () => open(() => onAdjustRouting!(target)),
                          style: style,
                          icon: const Icon(Icons.alt_route_rounded),
                          label: Text(routeLabel),
                        ),
                      if (canInvestigate)
                        OutlinedButton.icon(
                          key: const Key('target-copy-endpoint'),
                          onPressed: () => copyTargetEndpoint(context, target,
                              haptics: haptics),
                          style: style,
                          icon: const Icon(Icons.copy_rounded),
                          label: Text(text('复制目标', 'Copy target')),
                        ),
                      if (scope != null && check != null)
                        OutlinedButton.icon(
                          key: const Key('network-line-check'),
                          onPressed: check,
                          style: style,
                          icon: const Icon(Icons.fact_check_outlined),
                          label: Text(
                              text('按当前规则检查', 'Check under current rules')),
                        ),
                      if (canRestore)
                        OutlinedButton.icon(
                          key: const Key('network-line-restore-routing'),
                          onPressed: () => open(() => onRestoreRouting!(line)),
                          style: style,
                          icon: const Icon(Icons.undo_rounded),
                          label: Text(text(
                              '撤销这条换线授权', 'Revoke this rerouting permission')),
                        ),
                      if (onOpen != null &&
                          (scope != null ||
                              check != null ||
                              onAdjustRouting != null))
                        TextButton.icon(
                          key: const Key('network-line-target'),
                          onPressed: () => open(() => onOpen!(target)),
                          style: TextButton.styleFrom(
                              minimumSize: const Size(48, 48),
                              visualDensity: VisualDensity.standard),
                          icon: const Icon(Icons.arrow_forward_rounded),
                          label: Text(recordsLabel),
                        ),
                    ]),
                    const SizedBox(height: 12),
                    Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          if (routeTrail != null) routeTrail!,
                          _LineRouteCard(
                              line: line,
                              rerouted: rerouted,
                              rule: line.observation.rule.trim()),
                          const SizedBox(height: 16),
                          _withTraffic((traffic) =>
                              _TrafficReadings(line: line, traffic: traffic)),
                        ]),
                    if (line.observation.routeDecision?.review == null) ...[
                      const SizedBox(height: 10),
                      Text(
                          text('这条线路没有延迟测量记录',
                              'No connection delay measurements for this line'),
                          style: Theme.of(context).textTheme.bodySmall),
                    ],
                  ],
                )),
      ),
    );
  }
}

class _CloseConnectionButton extends StatefulWidget {
  const _CloseConnectionButton(
      {required this.onClose, required this.inPane, required this.haptics});

  final Future<bool> Function() onClose;
  final bool inPane;
  final NetPilotHaptics haptics;

  @override
  State<_CloseConnectionButton> createState() => _CloseConnectionButtonState();
}

class _CloseConnectionButtonState extends State<_CloseConnectionButton> {
  bool _pending = false;

  Future<void> _close() async {
    if (_pending) return;
    setState(() => _pending = true);
    unawaited(widget.haptics.selection());
    var closed = false;
    try {
      closed = await widget.onClose();
    } catch (_) {
      // Transport errors leave the connection available for another attempt.
    }
    if (!mounted) return;
    if (closed && !widget.inPane && ModalRoute.isCurrentOf(context) == true) {
      Navigator.of(context).pop();
    } else if (!closed) {
      setState(() => _pending = false);
      ScaffoldMessenger.maybeOf(context)
        ?..hideCurrentSnackBar()
        ..showSnackBar(SnackBar(
            content: Text(
                targetText(context, '未能断开连接', 'Could not close connection'))));
    }
  }

  @override
  Widget build(BuildContext context) => OutlinedButton.icon(
        key: const Key('network-line-close-connection'),
        onPressed: _pending ? null : _close,
        style: OutlinedButton.styleFrom(
            minimumSize: const Size(48, 48),
            visualDensity: VisualDensity.standard),
        icon: const Icon(Icons.link_off_rounded),
        label: Text(_pending
            ? targetText(context, '正在断开…', 'Closing…')
            : targetText(context, '断开连接', 'Close connection')),
      );
}

Future<void> showHomeNodeDetails(
  BuildContext context,
  Future<HomeNodeInspection?> inspection, {
  ValueChanged<TargetIdentityView>? onOpen,
  ValueChanged<TargetIdentityView>? onCheck,
  ValueChanged<TargetIdentityView>? onAdjustRouting,
  ValueChanged<HomeNetworkConnection>? onRestoreRouting,
  Future<void> Function(HomeNetworkConnection)? onInspectConnection,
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
    if (onInspectConnection != null) {
      await onInspectConnection(line);
      return;
    }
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
    this.monospaceSubtitle = false,
    this.titleMaxLines,
    this.trailingAction,
    this.onBack,
    this.closeIdentifier = homeNetworkInspectionCloseSemanticsIdentifier,
  });

  final IconData icon;
  final String title;
  final String? closeLabel;
  final String? subtitle;
  final bool monospaceSubtitle;
  final int? titleMaxLines;
  final Widget? trailingAction;
  final VoidCallback? onBack;
  final String closeIdentifier;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final style = theme.textTheme;
    return Row(children: [
      if (onBack != null)
        BackButton(onPressed: onBack)
      else
        ExperienceIconTile(icon, size: 36, tone: ExperienceTone.action),
      const SizedBox(width: NetPilotSpacing.sm),
      Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Semantics(
              header: true,
              child: Text(title,
                  maxLines: titleMaxLines,
                  overflow:
                      titleMaxLines == null ? null : TextOverflow.ellipsis,
                  style: style.titleLarge),
            ),
            if (subtitle != null)
              Text(subtitle!,
                  style: style.bodyMedium?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                    fontFamily: monospaceSubtitle ? 'monospace' : null,
                  )),
          ],
        ),
      ),
      const SizedBox(width: NetPilotSpacing.xxs),
      if (trailingAction != null) trailingAction!,
      if (closeLabel case final label?)
        HomeNetworkInspectionCloseButton(
            label: label, identifier: closeIdentifier),
    ]);
  }
}

class HomeNetworkInspectionCloseButton extends StatelessWidget {
  const HomeNetworkInspectionCloseButton(
      {super.key,
      required this.label,
      this.identifier = homeNetworkInspectionCloseSemanticsIdentifier});

  final String label;
  final String identifier;

  @override
  Widget build(BuildContext context) {
    void close() => Navigator.of(context).pop();
    return Semantics(
      identifier: identifier,
      label: label,
      button: true,
      enabled: true,
      onTap: close,
      excludeSemantics: true,
      child: IconButton(
        tooltip: label,
        onPressed: close,
        style: IconButton.styleFrom(
            foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant),
        icon: const Icon(Icons.close, size: 20),
      ),
    );
  }
}

class HomeProbeLatencyPill extends StatelessWidget {
  const HomeProbeLatencyPill({
    super.key,
    required PathProbeItemView measurement,
    this.selectorColors = false,
    this.delta,
  })  : _measurement = measurement,
        _nativeDelay = null;
  const HomeProbeLatencyPill.native({
    super.key,
    required int delayMs,
    this.selectorColors = false,
  })  : delta = null,
        _measurement = null,
        _nativeDelay = delayMs;

  final PathProbeItemView? _measurement;
  final int? _nativeDelay;
  final bool selectorColors;
  final int? delta;

  @override
  Widget build(BuildContext context) {
    final delay = _measurement?.delayMs ?? _nativeDelay!;
    final error = _measurement?.error.toLowerCase() ?? '';
    final timeout = error.contains('timeout') ||
        error.contains('timed out') ||
        error.contains('deadline exceeded');
    final failed = _measurement?.ok == false;
    final label = failed
        ? timeout
            ? targetText(context, '超时', 'Timeout')
            : targetText(context, '失败', 'Failed')
        : delta == null
            ? '$delay ms'
            : '$delay ms (${delta! > 0 ? '+' : ''}$delta)';
    final (surface, ink, border) = switch (delay) {
      _ when failed || selectorColors && delay >= 300 => (
          NetPilotTheme.problemSurface,
          NetPilotTheme.problem,
          NetPilotTheme.problemBorder,
        ),
      _ when delay < (selectorColors ? 120 : 100) => (
          NetPilotTheme.healthySurface,
          NetPilotTheme.healthy,
          NetPilotTheme.healthyBorder,
        ),
      < 220 when !selectorColors => (
          NetPilotTheme.graphBlue,
          NetPilotTheme.brand,
          const Color(0xffbfdbfe),
        ),
      _ => (
          NetPilotTheme.cautionSurface,
          NetPilotTheme.caution,
          NetPilotTheme.cautionBorder,
        ),
    };
    return DecoratedBox(
      decoration: BoxDecoration(
        color: surface,
        border: Border.all(color: border),
        borderRadius: BorderRadius.circular(NetPilotRadii.pill),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2.5),
        child: Text(
          label,
          style: Theme.of(context).textTheme.labelSmall?.copyWith(
                color: ink,
                fontFamily: 'monospace',
                fontWeight: FontWeight.w700,
              ),
        ),
      ),
    );
  }
}

class _LineRouteCard extends StatelessWidget {
  const _LineRouteCard({
    required this.line,
    required this.rerouted,
    required this.rule,
  });

  final HomeNetworkConnection line;
  final bool rerouted;
  final String rule;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context).textTheme;
    final detail = theme.bodySmall?.copyWith(color: NetPilotTheme.graphMuted);
    const telemetry = TextStyle(fontFamily: 'monospace');
    final reason = line.observation.routeDecision?.reason;
    final source = switch (line.observation.routeSource) {
      RuntimeRouteSource.netpilot =>
        text('NetPilot 选线', 'Selected by NetPilot'),
      RuntimeRouteSource.yaml => text('原配置', 'Original configuration'),
      RuntimeRouteSource.unknown =>
        text('选路来源待确认', 'Routing source unconfirmed'),
    };
    return ExperienceSection(
      radius: NetPilotRadii.hero,
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(spacing: 6, runSpacing: 5, children: [
              ExperienceStatusPill(
                label: source,
                dot: true,
                tone: rerouted ? ExperienceTone.action : ExperienceTone.neutral,
                maxLines: 2,
              ),
              // The generic smart-route label duplicates the NetPilot source.
              // Only add a second badge when the observation names a reason.
              if (rerouted &&
                  reason != null &&
                  reason != RuntimeRouteChangeReason.unknown)
                ExperienceStatusPill(
                  label: homeNetworkRouteReasonLabel(context, reason),
                  tone: ExperienceTone.action,
                  maxLines: 2,
                ),
            ]),
            const SizedBox(height: 10),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const ExperienceIconTile(Icons.alt_route_rounded,
                    size: 30, tone: ExperienceTone.action),
                const SizedBox(width: 8),
                Expanded(
                  child: line.hops.isEmpty && !line.direct
                      ? Text(text('未记录走哪条线路', 'No route recorded'))
                      : Text.rich(
                          TextSpan(children: [
                            TextSpan(
                                text: '${text('实际线路', 'Actual route')} · '
                                    '${text('本机', 'This device')} → '
                                    '${homeNetworkPath(context, line)} → '),
                            TextSpan(
                                text: targetEndpoint(line.target),
                                style: telemetry),
                          ]),
                          style: theme.titleSmall),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(homeNetworkConnectionState(context, line), style: detail),
            if (homeOriginalRoute(context, line) case final route?)
              Text('${text('原配置出口', 'Original route')} · $route',
                  style: detail),
            if (!rerouted && homeSelectionEvidence(context, line) == null)
              Text(
                  text('这条连接未记录选路依据，无法确认哪些线路参与了比较。',
                      'No selection evidence. The paths compared are unknown.'),
                  style: detail),
            if (rerouted) ...[
              if (homeSelectionEvidence(context, line) == null)
                Text(
                    homeRouteReason(context, line) ??
                        text('这次换线的原因未记录。',
                            'The reason for this route change was not recorded.'),
                    style: detail),
              Text(text('应用访问结果待确认。', 'App access is unconfirmed.'),
                  style: detail),
            ],
            if (rule.isNotEmpty || line.observation.lastEventAt > 0) ...[
              const Padding(
                  padding: EdgeInsets.symmetric(vertical: 8), child: Divider()),
              if (rule.isNotEmpty)
                Text.rich(
                    TextSpan(children: [
                      TextSpan(text: '${text('匹配的规则', 'Matched rule')} · '),
                      TextSpan(text: rule, style: telemetry),
                    ]),
                    style: detail),
              if (homeConnectionTime(context, line.observation)
                  case (final name, final value))
                Text.rich(
                    TextSpan(children: [
                      TextSpan(text: '$name  '),
                      TextSpan(text: value, style: telemetry),
                    ]),
                    style: detail),
            ],
          ],
        ),
      ),
    );
  }
}

class _TrafficReadings extends StatelessWidget {
  const _TrafficReadings({required this.line, this.traffic});
  final HomeNetworkConnection line;
  final RuntimeNodeTrafficView? traffic;

  @override
  Widget build(BuildContext context) {
    final flow = line.observation;
    final sample = line.transfer;
    final theme = Theme.of(context);
    final secondaryText = theme.textTheme.bodySmall
        ?.copyWith(color: theme.colorScheme.onSurfaceVariant);
    return ExperienceSection(
      radius: NetPilotRadii.hero,
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _DirectionReadings(
              upload: traffic?.upload ?? flow.uploadBytes,
              download: traffic?.download ?? flow.downloadBytes,
              sample: sample,
            ),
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
          shrinkWrap: flows.length <= compactSheetListLimit,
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
                    Text(targetText(context, '本次连接累计', 'Session totals')),
                    const SizedBox(height: 6),
                    _DirectionReadings(
                        upload: volume.upload, download: volume.download),
                  ],
                  const SizedBox(height: 12),
                  if (flows.isEmpty)
                    Row(children: [
                      const ExperienceIconTile(Icons.history_rounded),
                      const SizedBox(width: 10),
                      Expanded(
                          child: Text(
                              targetText(context, '本次会话暂无经过此节点的近期记录',
                                  'No recent connections through this node in this session'),
                              style: Theme.of(context)
                                  .textTheme
                                  .bodyMedium
                                  ?.copyWith(color: NetPilotTheme.graphMuted)))
                    ])
                  else
                    Text(targetText(context, '经过此点的近期记录 · ${flows.length}',
                        'Recent connections through this point · ${flows.length}')),
                ],
              );
            }
            final line = flows[index - 1];
            final changed =
                line.observation.routeSource == RuntimeRouteSource.netpilot;
            return Padding(
              padding: const EdgeInsets.only(top: 6),
              child: ExperienceSection(
                radius: NetPilotRadii.hero,
                child: ExperienceTactile(
                  child: ListTile(
                    leading: const ExperienceIconTile(Icons.timeline_rounded),
                    title: Text(targetEndpoint(line.target),
                        style: const TextStyle(fontFamily: 'monospace')),
                    subtitle: Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: Wrap(spacing: 5, runSpacing: 4, children: [
                        ExperienceStatusPill(
                          label: homeNetworkConnectionState(context, line),
                          tone: line.quality ==
                                  HomeNetworkConnectionQuality.twoWay
                              ? ExperienceTone.positive
                              : ExperienceTone.neutral,
                          maxLines: 2,
                        ),
                        if (targetRouteSourceLabel(
                                context, line.observation.routeSource)
                            case final source?)
                          ExperienceStatusPill(
                            label: source,
                            tone: changed
                                ? ExperienceTone.action
                                : ExperienceTone.neutral,
                            maxLines: 2,
                          ),
                      ]),
                    ),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () => Navigator.pop(context, line),
                  ),
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}

class _DirectionReadings extends StatelessWidget {
  const _DirectionReadings({
    required this.upload,
    required this.download,
    this.sample,
  });
  final int upload, download;
  final HomeNetworkTransfer? sample;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final type = Theme.of(context).textTheme;
    final directions = [
      (
        text('上传', 'Upload'),
        Icons.north_rounded,
        upload,
        sample?.averageUploadBytesPerSecond,
        sample?.peakUploadBytesPerSecond
      ),
      (
        text('下载', 'Download'),
        Icons.south_rounded,
        download,
        sample?.averageDownloadBytesPerSecond,
        sample?.peakDownloadBytesPerSecond
      ),
    ];
    return LayoutBuilder(builder: (context, constraints) {
      const gap = 8.0;
      final width = constraints.maxWidth < 220
          ? constraints.maxWidth
          : (constraints.maxWidth - gap) / 2;
      return Wrap(
        spacing: gap,
        runSpacing: gap,
        children: [
          for (final (label, icon, bytes, average, peak) in directions)
            SizedBox(
              width: width,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(colors: [
                    icon == Icons.north_rounded
                        ? NetPilotTheme.graphBlue
                        : const Color(0xffe9faf7),
                    NetPilotTheme.graphDeep
                  ], begin: Alignment.topLeft, end: Alignment.bottomRight),
                  borderRadius: BorderRadius.circular(16),
                  border: Border.all(color: NetPilotTheme.hairline),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(10),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(children: [
                        Icon(icon,
                            size: 17,
                            color: icon == Icons.north_rounded
                                ? NetPilotTheme.navigation
                                : NetPilotTheme.healthy),
                        const SizedBox(width: 4),
                        Expanded(child: Text(label, style: type.labelMedium)),
                      ]),
                      const SizedBox(height: 4),
                      Text(formatByteCount(bytes),
                          style: type.titleMedium?.copyWith(
                              fontFeatures: const [
                                FontFeature.tabularFigures()
                              ],
                              fontSize: 20,
                              fontWeight: FontWeight.w700,
                              color: NetPilotTheme.engineNavy)),
                      if (average != null && peak != null) ...[
                        const SizedBox(height: 6),
                        for (final (stat, rate) in [
                          (text('平均', 'Mean'), average),
                          (text('实测最高', 'Measured peak'), peak),
                        ])
                          Text.rich(
                              TextSpan(children: [
                                TextSpan(text: '$stat  '),
                                TextSpan(
                                    text: homeNetworkTransferRate(rate),
                                    style: const TextStyle(
                                        fontFamily: 'monospace')),
                              ]),
                              style: type.bodySmall
                                  ?.copyWith(color: NetPilotTheme.graphMuted)),
                      ],
                    ],
                  ),
                ),
              ),
            ),
        ],
      );
    });
  }
}

String homeNetworkConnectionState(
    BuildContext context, HomeNetworkConnection line) {
  final observation = line.observation;
  final (zh, en) =
      switch ((observation.uploadBytes > 0, observation.downloadBytes > 0)) {
    (true, true) => ('已记录发送和接收', 'Data sent and received'),
    (true, false) => ('仅见发送，结果待确认', 'Sent data. No reply recorded.'),
    (false, true) => ('只记录到接收', 'Only incoming data was recorded'),
    (false, false) => ('暂无收发数据记录', 'No data transfers recorded'),
  };
  return observation.active
      ? targetText(context, zh, en)
      : targetText(context, '连接已结束 · $zh', 'Connection closed · $en');
}
