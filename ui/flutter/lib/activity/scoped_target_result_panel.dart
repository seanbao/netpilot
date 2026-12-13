import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import '../bridge/scoped_target_transfer_models.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// One exact record/source, never a merged endpoint score or execution control.
/// Times are immutable reads; this panel has no timer, query, probe or mutation.
class ScopedTargetResultPanel extends StatelessWidget {
  const ScopedTargetResultPanel(
      {super.key,
      required this.record,
      required this.readUnixMs,
      this.showReadTimestamp = true,
      this.capturedSnapshot = false,
      this.summarizeConfirmedOutcome = false,
      this.nowUnixMs});
  final ScopedTargetTransferRecordView record;
  final int readUnixMs;
  final bool showReadTimestamp;
  final bool capturedSnapshot;
  final bool summarizeConfirmedOutcome;
  final int? nowUnixMs;
  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    String time(int value) => DateTime.fromMillisecondsSinceEpoch(value)
        .toLocal()
        .toString()
        .split('.')
        .first;
    String status(bool? value) => value == null
        ? text('未确认', 'Unconfirmed')
        : value
            ? text('有效', 'Valid')
            : text('无效', 'Not valid');
    final source = record.source, transfer = record.transfer;
    final setupPriors = validateScopedProxySetupPriors(record.facts,
        snapshotUnixMs: readUnixMs);
    final responseStartPriors = validateScopedResponseStartPriors(record.facts,
        snapshotUnixMs: readUnixMs);
    final datagramAttempts = validateScopedDatagramAttempts(record.facts,
        snapshotUnixMs: readUnixMs);
    final hasDatagramReply = datagramAttempts.any((a) => a.matchedReply);
    final hasDatagramSetupFailure = datagramAttempts.any((a) => a.setupFailed);
    final hasDatagramTimeout =
        datagramAttempts.any((a) => a.quicInitialTimedOut);
    final udp = record.facts.target.protocol == 'udp';
    final race = record.facts.hasLastTlsHelloRace()
        ? record.facts.lastTlsHelloRace
        : null;
    final now = nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;
    final expired = transfer != null &&
        (now < transfer.createdAtUnixMs.toInt() ||
            now >= transfer.validUntilUnixMs.toInt());
    final state = transfer?.state;
    final title = transfer == null && datagramAttempts.isNotEmpty
        ? hasDatagramReply
            ? text('已有双向 UDP 报文，访问结果未确认',
                'Bidirectional UDP observed; access result unconfirmed')
            : hasDatagramTimeout
                ? text('QUIC 初包回应超时', 'QUIC Initial reply timed out')
                : text('UDP 代理通道建立失败', 'UDP proxy setup failed')
        : expired
            ? text('这份传输历史已过期', 'This transfer history expired')
            : switch (state) {
                'collecting' when udp => text('正在收集独立 UDP 关联的下载速率',
                    'Collecting download rates from independent UDP associations'),
                'collecting' => text('仍在收集原路径的传输记录',
                    'Collecting original-path transfer records'),
                'trial_issued' => text('曾发放有限试用', 'A finite trial was issued'),
                'trial_expired' =>
                  text('原试用期限已结束', 'The original trial deadline ended'),
                'trial_stopped' => text('这轮试用已停止', 'This trial was stopped'),
                'preference_retired' when udp => text('UDP 路径偏好已暂停五分钟',
                    'UDP path preference suspended for five minutes'),
                'preference_retired' => text('原比较偏好已撤销',
                    'The original comparison preference was withdrawn'),
                'comparison_ready' => text('已有合格的可比传输片段',
                    'Qualified transfer segments can be compared'),
                'incomparable' => text(
                    '这份记录暂不能比较', 'These records cannot currently be compared'),
                'expired' => text('这份传输历史已过期', 'This transfer history expired'),
                _ => text('传输结论未确认', 'Transfer conclusion unconfirmed'),
              };
    String lane(String value) => switch (value) {
          'rank_selected' => text('按排序首选尝试', 'Rank-selected attempt'),
          'tls_hello_race' => text('TLS 握手竞速', 'TLS handshake race'),
          'ordered_prebusiness_fallback' =>
            text('业务发送前的有序备选', 'Ordered pre-business fallback'),
          'trial_candidate' => text('有限试用候选', 'Finite trial candidate'),
          'trial_restore_baseline' =>
            text('试用后恢复原基线', 'Trial baseline restoration'),
          _ => text('尝试类别未确认', 'Attempt lane unconfirmed'),
        };
    String basis(String value) => switch (value) {
          'original_rule_preferred' =>
            text('优先保留原规则', 'Original rule preference'),
          'short_connection_exploration' => text('使用本次短连接比较授权线路',
              'Comparing an authorized route on this connection'),
          'highest_weighted_score' =>
            text('已有依据的综合排序', 'Evidence-weighted ranking'),
          'only_eligible_path' => text('唯一符合约束的路径', 'Only eligible path'),
          'preference_tie_break' => text('相近路径的偏好判定', 'Preference tie-break'),
          'previous_plan_hysteresis' =>
            text('保持先前稳定选择', 'Previous-plan stability'),
          'transfer_baseline_collecting' =>
            text('先观察原传输基线', 'Collecting transfer baseline'),
          'transfer_trial_collecting' =>
            text('收集试用传输线索', 'Collecting trial transfer evidence'),
          'transfer_trial_ended' =>
            text('试用已结束，保留基线', 'Trial ended; preserve baseline'),
          'target_transfer_preferred' =>
            text('这个目标的传输比较', 'This target’s transfer comparison'),
          'transfer_consistency_preferred' =>
            text('多次下载的典型速率更高', 'Higher typical download rate'),
          'transfer_baseline_retained' => text('未证实下载更快，保持现有路径',
              'No confirmed transfer improvement; keeping the established path'),
          'fixed_path' => text('明确固定路径', 'Explicit fixed path'),
          _ => text('排序依据未确认', 'Rank basis unconfirmed'),
        };
    String stage(String value) => switch (value) {
          'adapter_error' =>
            text('这次尝试未取得连接', 'This attempt did not obtain a connection'),
          'adapter_return' =>
            text('适配器返回连接对象', 'Adapter returned a connection object'),
          'transport_opened' => text('传输对象已登记，远端握手未确认',
              'Transport object recorded; remote handshake unconfirmed'),
          'transport_progress' =>
            text('观察到传输字节进展', 'Transport byte progress observed'),
          'transport_closed' => text('传输对象已关闭', 'Transport object closed'),
          _ => text('结果层级未确认', 'Outcome stage unconfirmed'),
        };
    String withdrawal(String value) => switch (value) {
          'udp_upload_dominant' => text('完整一秒内上传量超过下载量',
              'Upload exceeded download in a complete one-second window'),
          'quic_initial_timeout' => text('连续两次 QUIC 初包未收到回应',
              'Two consecutive QUIC Initial attempts received no reply'),
          'dial_timeout' =>
            text('本轮建连预算耗尽', 'This connection attempt exhausted its budget'),
          'connection_refused' => text(
              '候选连接被明确拒绝', 'The candidate connection was explicitly refused'),
          'early_progress_budget' =>
            text('有限试用未取得足够进展', 'The finite trial made insufficient progress'),
          'actual_path_changed' =>
            text('实际路径身份发生变化', 'Actual path identity changed'),
          'contrary_active_progress' || 'rate_advantage_lost' => text(
              '后续活跃传输不再支持原优势',
              'Later active transfers no longer support the original advantage'),
          'review_path_changed' =>
            text('复核路径身份发生变化', 'Review path identity changed'),
          _ => text('停止或撤销依据未确认', 'Stop or withdrawal basis unconfirmed'),
        };
    Widget path(pb.RuntimeEnhancementTargetTransferPathSummary p) => Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(p.direction == 'direct'
              ? text('直连路径', 'Direct path')
              : text('已审阅代理路径', 'Reviewed proxy path')),
          if (udp)
            Text(
                '${p.sampleCount} ${text('个独立 UDP 关联', 'independent UDP associations')}')
          else
            Text(
                '${p.sampleCount} ${text('个合格片段，其中试用', 'qualified segments; trial segments')}: ${p.trialSampleCount}'),
          Text(
              '${text('被动传输速率范围', 'Passive transport-rate range')}: ${p.lowerBytesPerSecond.toStringUnsigned()}–${p.upperBytesPerSecond.toStringUnsigned()} B/s'),
          if (p.consistentIdentity && p.adapterChain.isNotEmpty)
            Text(
                '${text('观察到的出口链', 'Observed egress chain')}: ${p.adapterChain.join(' → ')}'),
          if (!p.consistentIdentity)
            Text(text('路径身份不一致，不用首个样本冒充当前节点。',
                'Path identity differs; the first sample is not the current node.')),
          Text(
              '${text('请求地址（不是已确认源站）', 'Requested address (not confirmed origin)')}: ${p.destinationIsFakeIp ? text('虚拟地址', 'Synthetic address') : p.requestedAddress.isEmpty ? text('未确认', 'Unconfirmed') : p.requestedAddress}'),
        ]));
    final trial = transfer?.hasTrial() == true ? transfer!.trial : null;
    final continuation = transfer?.hasReviewContinuation() == true
        ? transfer!.reviewContinuation
        : null;
    final comparisonIds = <String>{
      if (transfer?.comparisonIdentitySha256.isNotEmpty == true)
        transfer!.comparisonIdentitySha256,
      if (continuation?.currentComparisonIdentitySha256.isNotEmpty == true)
        continuation!.currentComparisonIdentitySha256,
    };
    bool matchesComparison(pb.RuntimeEnhancementTargetTransferAdoption a) =>
        comparisonIds.contains(a.selection.comparisonIdentitySha256) &&
        a.candidateIdentity == a.selection.selectedCandidateIdentity &&
        a.selection.actualAttemptLane == 'rank_selected';
    bool hasObservedRoute(pb.RuntimeEnhancementTargetTransferAdoption a) =>
        (a.stage == 'transport_progress' || a.stage == 'transport_closed') &&
        a.uploadBytes > Int64.ZERO &&
        a.downloadBytes > Int64.ZERO &&
        a.adapterChain.isNotEmpty &&
        (a.adapterChain.length == 1 || !a.adapterChain.contains('DIRECT'));
    bool transferPreferred(pb.RuntimeEnhancementTargetTransferAdoption a) =>
        const {
          'target_transfer_preferred',
          'transfer_consistency_preferred',
        }.contains(a.selection.rankBasis) &&
        matchesComparison(a) &&
        hasObservedRoute(a);
    ({Text summary, String route, bool fallback})? routeSummary(
        pb.RuntimeEnhancementTargetTransferAdoption a) {
      final fallback =
          a.selection.actualAttemptLane == 'ordered_prebusiness_fallback' &&
              a.candidateIdentity != a.selection.selectedCandidateIdentity &&
              hasObservedRoute(a);
      if (!fallback && !transferPreferred(a)) return null;
      final direct =
          a.adapterChain.length == 1 && a.adapterChain.single == 'DIRECT';
      final route =
          direct ? text('直连', 'Direct') : a.adapterChain.reversed.join(' → ');
      final description = fallback
          ? text('首选线路未能连接，本次改走「$route」',
              'The first path could not connect. This connection used $route')
          : text('NetPilot 对比传输记录后选了「$route」',
              'NetPilot chose $route after comparing transfer records');
      final history = expired
          ? text('已过期的连接记录', 'Expired connection record')
          : text('连接记录', 'Connection record');
      final key = fallback && direct
          ? 'scoped-direct-fallback-tip'
          : fallback
              ? 'scoped-fallback-route-tip'
              : 'scoped-transfer-route-tip';
      final summary = Text(
        [
          history,
          description,
          time(a.observedAtUnixMs.toInt()),
          if (!fallback)
            text('传输记录仍不代表应用成功', 'application success remains unconfirmed'),
        ].join(' · '),
        key: ValueKey('$key:${record.facts.id}:${a.attemptId}'),
        style: Theme.of(context)
            .textTheme
            .bodySmall
            ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
      );
      return (summary: summary, route: route, fallback: fallback);
    }

    ({
      String attempt,
      Int64 observed,
      Text summary,
      String route,
      bool fallback
    })? latestRoute;
    for (final a in transfer?.adoptions ?? const []) {
      if (latestRoute != null && a.observedAtUnixMs < latestRoute.observed) {
        continue;
      }
      if (routeSummary(a) case final result?) {
        latestRoute = (
          attempt: a.attemptId,
          observed: a.observedAtUnixMs,
          summary: result.summary,
          route: result.route,
          fallback: result.fallback,
        );
      }
    }

    final confirmedOutcome = summarizeConfirmedOutcome ? latestRoute : null;
    final originalRoute = source.originalAdapter == 'DIRECT'
        ? text('直连', 'Direct')
        : source.originalAdapter;
    final readSummary = <Widget>[
      if (confirmedOutcome == null)
        Text(
            '${text('原配置出口', 'Original configuration egress')}: ${source.originalAdapter}',
            style: Theme.of(context).textTheme.titleSmall),
      if (record.facts.hasTarget())
        Text(
            '${text('适用目标', 'Applies to')}: ${targetEndpoint(enhancementCacheTargetView(record.facts.target))} · ${record.facts.target.protocol.toUpperCase()}'),
      Text(title, key: ValueKey('scoped-transfer-state:${record.facts.id}')),
      if (race != null) ...[
        Text(
            '${text('最近一次 TLS 握手竞速 · ServerHello 耗时', 'Latest TLS handshake race · ServerHello')} ${(race.clientHelloToServerHelloUs.toInt() / 1000).toStringAsFixed(1)} ms',
            key: ValueKey('scoped-tls-hello-race:${record.facts.id}')),
        Text(
            '${text('握手观察时间', 'Handshake observed')} · ${time(race.observedAtUnixMs.toInt())}'),
      ],
      if (continuation?.phase == 'comparison_ready') ...[
        Text(text('已有新的可比较记录', 'New transfer records are ready to compare'),
            key: ValueKey('scoped-review-state:${record.facts.id}')),
        Text(text('这是后续复核的历史结论，不代表现在已采用或应用任务成功。',
            'This is a subsequent-review history conclusion, not proof of current adoption or application-task success.')),
      ],
      if (state == 'trial_stopped' || state == 'trial_expired')
        Text(text('本轮试用结束不会关闭已建立的连接，正在进行的连接不受影响；网络变化仍可能中断连接。',
            'Existing connections stay open when this trial ends; network changes can still interrupt them.')),
      if (showReadTimestamp)
        Text('${text('最近读取', 'Last read')}: ${time(readUnixMs)}'),
      Text(text('每条记录属于独立授权与来源；同一目标不会按最新记录自动合并。',
          'Each record belongs to its own permission and source; records for one target are not merged by newest time.')),
    ];
    final transferFacts = <Widget>[
      if (transfer != null) ...[
        Text(text('以下是传输历史，不是当前执行、网站或下载成功证明。',
            'The following is transfer history, not proof of current execution, website access or download success.')),
        if (trial != null) ...[
          Text(
              '${text('原发放上限', 'Original issued ceiling')}: ${trial.maxNewConnections} ${text('次后续连接', 'future connections')} · ${text('并发上限', 'concurrency ceiling')}: ${trial.maxConcurrentConnections}'),
          Text(
              '${text('原试用期限', 'Original trial deadline')}: ${time(trial.validUntilUnixMs.toInt())}'),
          Text(
              '${text('最近读取的剩余额度', 'Remaining allowance at last read')}: ${record.remaining?.toString() ?? text('未确认', 'Unconfirmed')}',
              key: ValueKey('scoped-remaining:${record.facts.id}')),
          Text(
              '${text('已使用 / 活跃连接', 'Used / active connections')}: ${record.used?.toString() ?? text('未确认', 'Unconfirmed')} / ${record.active?.toString() ?? text('未确认', 'Unconfirmed')}'),
          Text(
              '${text('最近读取时原试用是否停止', 'Original trial retired at last read')}: ${record.budgetRetired == null ? text('未确认', 'Unconfirmed') : record.budgetRetired! ? text('已停止', 'Retired') : text('未停止', 'Not retired')}'),
        ],
        Text(
            '${text('最近读取时的来源', 'Source at last read')}: ${status(record.sourceCurrent)}'),
        Text(
            '${text('最近读取时的授权', 'Permission at last read')}: ${status(record.permissionCurrent)}'),
        for (final a in transfer.adoptions) ...[
          const SizedBox(height: 8),
          if (a.attemptId != latestRoute?.attempt)
            if (routeSummary(a) case final result?) result.summary,
          Text(stage(a.stage),
              key: ValueKey(
                  'scoped-adoption:${record.facts.id}:${a.attemptId}')),
          Text(
              '${text('排序依据', 'Rank basis')}: ${basis(a.selection.rankBasis)}'),
          Text(
              '${text('尝试方式', 'Attempt method')}: ${lane(a.selection.actualAttemptLane)}'),
          if (matchesComparison(a) && !transferPreferred(a))
            Text(text('这次实际尝试关联到所示比较；仍不代表应用成功。',
                'This actual attempt is linked to this comparison; application success remains unconfirmed.')),
          Text(
              '${text('观察字节 上行 / 下行', 'Observed bytes up / down')}: ${a.uploadBytes.toStringUnsigned()} / ${a.downloadBytes.toStringUnsigned()}'),
        ],
        if (transfer.adoptions.isEmpty)
          Text(text('尚无可关联的实际采用回执；比较就绪不代表已经换路。',
              'No correlated actual-use receipt; comparison readiness does not establish a route change.')),
        if (transfer.hasWithdrawal())
          Text(
              '${text('已记录停止或撤销依据', 'Recorded stop or withdrawal')}: ${withdrawal(transfer.withdrawal.reasonCode)} · ${time(transfer.withdrawal.observedAtUnixMs.toInt())}'),
      ],
    ];
    final proofBoundary = text(
        '连接对象或字节进展不能证明 TCP 远端握手、TLS、HTTP、文件完成或日常提速。原连接不迁移，请在原应用中重试新连接。',
        'A connection object or byte progress cannot establish a remote TCP handshake, TLS, HTTP, file completion or everyday speed improvement. Existing connections are not migrated; retry new connections in the original app.');
    Widget technicalDetails(
            {required Key key, required List<Widget> children}) =>
        ExpansionTile(
          key: key,
          title: Text(text('技术细节', 'Technical details')),
          childrenPadding: const EdgeInsets.symmetric(horizontal: 16),
          children: [SelectionArea(child: Column(children: children))],
        );
    return Semantics(
        container: true,
        identifier: 'netpilot.scoped-result.${record.facts.id}',
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (confirmedOutcome case final result?) ...[
            ExperienceMessage(
              key: result.summary.key,
              icon: Icons.alt_route_rounded,
              tone: expired ? ExperienceTone.neutral : ExperienceTone.positive,
              title: expired
                  ? text('已过期的选路记录', 'Expired route selection record')
                  : result.fallback
                      ? text('已确认换线', 'Route change confirmed')
                      : text(
                          '已按传输表现选路', 'Route selected using transfer evidence'),
              body: [
                if (originalRoute.isNotEmpty)
                  text('原配置出口 · $originalRoute',
                      'Original route · $originalRoute'),
                text(
                    '实际出口 · ${result.route}', 'Actual route · ${result.route}'),
                if (result.fallback)
                  text('首选线路未能连接，这次用了获准的备用线路。',
                      'The first path could not connect. This connection used an approved backup.')
                else
                  text('NetPilot 对比了这个目标的传输记录，再选择本次出口。',
                      'NetPilot chose this route after comparing transfer records for this destination.'),
                text('记录时间 · ${time(result.observed.toInt())}',
                    'Recorded at · ${time(result.observed.toInt())}'),
                if (record.facts.hasTarget())
                  text(
                      '适用目标 · ${targetEndpoint(enhancementCacheTargetView(record.facts.target))} · ${record.facts.target.protocol.toUpperCase()}',
                      'Applies to · ${targetEndpoint(enhancementCacheTargetView(record.facts.target))} · ${record.facts.target.protocol.toUpperCase()}'),
                text('访问结果待确认。', 'Access result unconfirmed.'),
              ].join('\n'),
            ),
            const SizedBox(height: 8),
          ] else ...[
            ...readSummary,
            if (latestRoute case final latest?)
              Padding(
                  padding: const EdgeInsets.symmetric(vertical: 8),
                  child: latest.summary),
          ],
          if (transfer == null)
            Text(text('只有保留的连接观察，尚无传输比较。',
                'Only retained connection observations; no transfer comparison yet.')),
          if (transfer != null) ...[
            if (confirmedOutcome == null) ...transferFacts,
            ExpansionTile(
                key: ValueKey('scoped-transfer-details:${record.facts.id}'),
                title: Text(text('查看传输片段', 'View transfer segments')),
                childrenPadding: const EdgeInsets.symmetric(horizontal: 16),
                expandedCrossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (confirmedOutcome != null) ...[
                    ...readSummary,
                    ...transferFacts,
                    Text(proofBoundary),
                    const SizedBox(height: 12),
                  ],
                  if (transfer.paths.isNotEmpty)
                    Text(text('最初的比较记录', 'Original comparison records')),
                  for (final p in transfer.paths) path(p),
                  for (final a in transfer.adoptions)
                    if (a.adapterChain.isNotEmpty)
                      Text(
                          '${text('实际连接的观察出口链', 'Observed actual connection chain')}: ${a.adapterChain.join(' → ')}'),
                  if (transfer.reviewPaths.isNotEmpty)
                    Text(text('后续普通连接的复核片段',
                        'Later ordinary-connection review segments')),
                  for (final p in transfer.reviewPaths) path(p),
                ]),
            if (continuation != null)
              ExpansionTile(
                  title: Text(text('后续复核历史', 'Subsequent review history')),
                  childrenPadding: const EdgeInsets.symmetric(horizontal: 16),
                  children: [
                    Text(
                        '${text('证据代次', 'Evidence generation')}: ${continuation.generation}'),
                    Text(
                        '${text('记录期限', 'Record deadline')}: ${time(continuation.validUntilUnixMs.toInt())}'),
                    Text(text('这些后续复核不增加试用次数或延长原期限。',
                        'These later reviews do not add trial credits or extend original deadlines.')),
                    Text(text('最近的路径记录', 'Latest path records')),
                    for (final cohort in continuation.latest) ...[
                      Text(cohort.source == 'first_review'
                          ? text('首次复核记录', 'First review records')
                          : cohort.source == 'ordinary_review'
                              ? text('后续普通复核记录',
                                  'Subsequent ordinary review records')
                              : text('最初的比较记录', 'Original comparison records')),
                      path(cohort.path),
                    ],
                    for (final p in continuation.pending) path(p),
                  ]),
          ],
          technicalDetails(
              key: ValueKey('scoped-technical-details:${record.facts.id}'),
              children: [
                if (race != null) ...[
                  Text(
                      '${text('TLS 首选候选', 'TLS primary candidate')} · ${race.primaryCandidateIdentity}'),
                  Text(
                      '${text('TLS 备用候选', 'TLS secondary candidate')} · ${race.secondaryCandidateIdentity}'),
                  Text(
                      '${text('先返回 ServerHello 的路径', 'First ServerHello')} · ${race.winnerCandidateIdentity} · ${race.clientHelloToServerHelloUs} µs'),
                  Text(
                      '${text('胜出尝试标识', 'Winning attempt ID')} · ${race.winnerAttemptId}'),
                ],
                if (transfer != null) ...[
                  Text(
                      '${text('读取时的回执有效性', 'Receipt validity at last read')}: ${status(record.receiptCurrent)}'),
                  Text(capturedSnapshot
                      ? text('核对结果来自采集这条记录时的快照。翻页时沿用同一份结果。',
                          'These checks were captured with this record. Later pages use the same snapshot.')
                      : text('这些核对结果只适用于本条记录的读取时间。',
                          'These checks apply to this record at the time it was read.')),
                  if (record.current != null &&
                      record.current!.observedAtUnixMs.toInt() > 0)
                    Text(
                        '${text('核验时间', 'Check time')}: ${time(record.current!.observedAtUnixMs.toInt())}'),
                ],
                Text(
                    '${text('授权记录', 'Permission record')}: ${record.facts.recordId}'),
                Text(
                    '${text('原规则来源标识', 'Original rule source')}: ${source.ruleSpace} · ${source.ruleFingerprint}'),
                Text(
                    '${text('网络范围', 'Network context')}: ${source.networkContextId}'),
                Text('${text('解析范围', 'DNS context')}: ${source.dnsContextId}'),
                for (final p in record.facts.paths)
                  Text(
                      '${text('路径身份（不是节点名称）', 'Path identity (not node name)')}: ${p.candidateIdentity}'),
                if (datagramAttempts.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                      hasDatagramSetupFailure
                          ? text(
                              'UDP 报文与通道建立记录', 'UDP datagram and setup records')
                          : hasDatagramTimeout
                              ? text('UDP 报文记录', 'UDP datagram records')
                              : text('匹配的双向 UDP 报文',
                                  'Matched bidirectional UDP datagrams'),
                      key: ValueKey(
                          'scoped-datagram-attempts:${record.facts.id}')),
                  if (hasDatagramReply)
                    Text(text('这是同一实际对端的收发记录，不是 RTT、TLS、HTTP 或应用任务成功；不授予选路权限。',
                        'These are sent/received facts for the same actual peer, not RTT, TLS, HTTP or application-task success; they grant no routing permission.')),
                  if (record.facts.datagramAttemptsTruncated)
                    Text(text('仅保留最近的有界报文记录；不是完整访问历史。',
                        'Only bounded recent datagram records are retained; this is not the complete access history.')),
                  for (final attempt in datagramAttempts) ...[
                    const SizedBox(height: 8),
                    Text(
                        '${attempt.facts.attemptId} · ${attempt.facts.candidateIdentity}'),
                    if (attempt.setupFailed)
                      Text(text('代理通道建立失败', 'Proxy setup failed'))
                    else ...[
                      Text(formatHostPort(
                          attempt.facts.peerIp, attempt.facts.peerPort)),
                      Text(
                          '${text('发送 / 接收字节', 'Sent / received bytes')}: ${attempt.facts.sentBytes.toStringUnsigned()} / ${attempt.facts.receivedBytes.toStringUnsigned()}'),
                      if (attempt.quicInitialState.startsWith('quic_') ||
                          attempt.firstReplyElapsedMs > 0)
                        Wrap(spacing: 8, children: [
                          if (attempt.quicInitialState == 'quic_v1_initial')
                            const Chip(label: Text('QUIC v1')),
                          if (attempt.quicInitialState == 'quic_v2_initial')
                            const Chip(label: Text('QUIC v2')),
                          if (attempt.firstReplyElapsedMs > 0)
                            Chip(
                                label: Text(text(
                                    '首包回应 ${attempt.firstReplyElapsedMs} ms',
                                    'First reply ${attempt.firstReplyElapsedMs} ms'))),
                          if (attempt.quicInitialTimedOut)
                            Chip(
                                label: Text(
                                    text('初包回应超时', 'Initial reply timed out'))),
                          if (attempt.quicInitialFallbackUsed)
                            Chip(
                                label: Text(text(
                                    'QUIC 初包回退 · 尝试 ${attempt.quicInitialAttemptCount} 路',
                                    'QUIC initial fallback · ${attempt.quicInitialAttemptCount} paths'))),
                        ]),
                    ],
                    Text(
                        '${text('原始开始 / 观察时间', 'Original start / observation')}: ${time(attempt.facts.startedAtUnixMs.toInt())} / ${time(attempt.facts.observedAtUnixMs.toInt())}'),
                    Text(
                        '${text('原记录截止时间', 'Original record deadline')}: ${time(attempt.facts.validUntilUnixMs.toInt())}'),
                    if (attempt.facts.adapterChain.isNotEmpty)
                      Text(attempt.facts.adapterChain.join(' → ')),
                  ],
                ],
                if (setupPriors.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(text('代理通道等待', 'Proxy command waiting'),
                      key: ValueKey('scoped-setup-priors:${record.facts.id}')),
                  Text(text('确认代理命令 ACK 不等于目标 TCP、TLS、HTTP 或应用任务成功。',
                      'A confirmed proxy command ACK does not establish target TCP, TLS, HTTP or application-task success.')),
                  Text(text('下列资格保留自快照采集时，不是实时授权或本次续页重新核验。',
                      'Eligibility below was captured with the snapshot, not live permission or a new check by this continuation.')),
                  for (final prior in setupPriors) ...[
                    const SizedBox(height: 8),
                    Text(prior.facts.candidateIdentity),
                    Text(
                        '${prior.facts.protocol == 'socks5_connect' ? 'SOCKS5 CONNECT' : 'HTTP CONNECT'} · P50 ${prior.facts.waitingP50Ms} ms · ${prior.facts.sampleCount} ${text('个 ACK 等待样本', 'ACK waiting samples')}'),
                    Text(
                        '${text('请求地址（不是已确认源站）', 'Requested address (not confirmed origin)')}: ${prior.facts.requestedAddress}'),
                    Text(
                        '${text('首次 / 最近观察', 'First / last observation')}: ${time(prior.facts.firstObservedUnixMs.toInt())} / ${time(prior.facts.lastObservedUnixMs.toInt())}'),
                    Text(
                        '${text('原记录截止时间', 'Original record deadline')}: ${time(prior.facts.validUntilUnixMs.toInt())}'),
                    Text(
                        '${text('采集时样本链来源 / 授权', 'Captured sample-chain source / permission')}: ${status(prior.sourceCurrent)} / ${status(prior.permissionCurrent)}'),
                    Text(prior.eligibleForRank == null
                        ? text('采集时的等待参考资格未知。',
                            'Eligibility as a waiting reference was unknown at capture.')
                        : prior.eligibleForRank!
                            ? text('采集时可作为后续新连接的等待参考；不代表已换路或目标成功。',
                                'At capture, eligible as a waiting reference for future new connections; not proof of a route change or target success.')
                            : text('采集时不能作为后续新连接的等待参考，仅保留观察。',
                                'At capture, not eligible as a waiting reference for future new connections; retained observation only.')),
                    if (prior.facts.state == 'historical' ||
                        now >= prior.facts.validUntilUnixMs.toInt())
                      Text(text('这份等待记录仅作历史，不恢复原授权或期限。',
                          'This waiting record is historical only; it does not restore permission or its original deadline.')),
                  ],
                ],
                if (responseStartPriors.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                      responseStartPriors.any((p) =>
                              p.facts.measurementKind ==
                              'short_exchange_waiting')
                          ? text('首次下行与短连接往返等待',
                              'First downstream and short-exchange waiting')
                          : text('首次下行等待（含客户端调度/消费）',
                              'First downstream waiting (includes client scheduling/consumption)'),
                      key:
                          ValueKey('scoped-response-start:${record.facts.id}')),
                  Text(text(
                      '这是从拨号开始到首次读取下行字节的等待，独立于代理命令 ACK。不是网络 RTT，也不代表目标 TCP、TLS、HTTP 或应用任务成功。',
                      'This is waiting from dial start to the first downstream read, separate from proxy command ACK. It is not network RTT or proof of target TCP, TLS, HTTP or application-task success.')),
                  if (responseStartPriors.any((p) =>
                      p.facts.measurementKind == 'short_exchange_waiting'))
                    Text(text('短连接往返等待还包括后续上行后套接字等待读到数据的时间。',
                        'Short-exchange waiting also includes time spent reading the socket after later uploads.')),
                  Text(text('资格保留自快照采集时，不是实时授权或续页重新核验。',
                      'Eligibility was captured with the snapshot, not live permission or a new check by this continuation.')),
                  for (final prior in responseStartPriors) ...[
                    const SizedBox(height: 8),
                    Text(prior.facts.candidateIdentity),
                    Text(prior.facts.measurementKind == 'short_exchange_waiting'
                        ? 'P50 ${prior.facts.waitingP50Ms} ms · ${prior.facts.sampleCount} ${text('个短连接往返等待样本', 'short-exchange waiting samples')}'
                        : 'P50 ${prior.facts.waitingP50Ms} ms · ${prior.facts.sampleCount} ${text('个首次下行样本', 'first-downstream samples')}'),
                    Text(
                        '${text('首次 / 最近观察', 'First / last observation')}: ${time(prior.facts.firstObservedUnixMs.toInt())} / ${time(prior.facts.lastObservedUnixMs.toInt())}'),
                    Text(
                        '${text('原记录截止时间', 'Original record deadline')}: ${time(prior.facts.validUntilUnixMs.toInt())}'),
                    Text(
                        '${text('采集时样本链来源 / 授权', 'Captured sample-chain source / permission')}: ${status(prior.sourceCurrent)} / ${status(prior.permissionCurrent)}'),
                    if (prior.facts.measurementKind == 'short_exchange_waiting')
                      Text(
                          "${text('后续往返等待参考资格', 'Later exchange waiting eligibility')} · ${status(prior.eligibleForRank)}")
                    else
                      Text(prior.eligibleForRank == null
                          ? text('采集时的首次下行等待参考资格未知。',
                              'Eligibility as a first-downstream waiting reference was unknown at capture.')
                          : prior.eligibleForRank!
                              ? text('采集时可作为后续新连接的首次下行等待参考；不代表已换路或任务成功。',
                                  'At capture, eligible as a first-downstream waiting reference for future new connections; not proof of a route change or task success.')
                              : text('采集时不能作为后续新连接的首次下行等待参考，仅保留观察。',
                                  'At capture, not eligible as a first-downstream waiting reference for future new connections; retained observation only.')),
                    if (prior.facts.state == 'historical' ||
                        now >= prior.facts.validUntilUnixMs.toInt())
                      if (prior.facts.measurementKind ==
                          'short_exchange_waiting')
                        Text(text('这份短连接往返记录已过期。',
                            'This short-exchange record expired.'))
                      else
                        Text(text('这份首次下行等待记录仅作历史，不恢复原授权或期限。',
                            'This first-downstream waiting record is historical only; it does not restore permission or its original deadline.')),
                  ],
                ],
              ]),
          if (confirmedOutcome == null) Text(proofBoundary),
        ]));
  }
}
