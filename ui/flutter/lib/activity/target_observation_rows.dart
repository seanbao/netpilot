part of 'target_details_page.dart';

// Native pages retain source order. The first page need not cover the
// newest event for this target, so label only the range we actually read.
String _observationTimeRange(
    BuildContext context, int firstObserved, int lastObserved) {
  final start = targetTimestamp(context, firstObserved);
  final end = targetTimestamp(context, lastObserved);
  if (start == end) return start;
  final sameDate = start.split(' ').first == end.split(' ').first;
  return '$start – ${sameDate ? end.split(' ').last : end}';
}

class _ObservationSummary extends StatelessWidget {
  const _ObservationSummary({
    required this.scope,
    required this.count,
    required this.total,
    required this.firstObserved,
    required this.lastObserved,
    required this.loadingMore,
    required this.moreFailed,
    required this.onMore,
  });

  final Widget? scope;
  final int count, total;
  final int? firstObserved, lastObserved;
  final bool loadingMore, moreFailed;
  final VoidCallback? onMore;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall
        ?.copyWith(color: theme.colorScheme.onSurfaceVariant);
    final partial = count < total;
    return Column(
      key: const Key('target-recent-result'),
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(children: [
          const Icon(Icons.history_rounded,
              color: NetPilotTheme.brand, size: 18),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              partial
                  ? text('共 $total 条记录 · 已读 $count 条',
                      '$count of $total records loaded')
                  : text(
                      '已读取 $count 条连接记录',
                      count == 1
                          ? '1 connection record loaded'
                          : '$count connection records loaded'),
              style: theme.textTheme.titleSmall,
            ),
          ),
          if (partial)
            TextButton(
              key: const Key('target-observation-more'),
              onPressed: onMore,
              child: Text(loadingMore
                  ? text('正在读取…', 'Loading…')
                  : moreFailed
                      ? text('重试读取', 'Retry')
                      : text('读取更多', 'Load more')),
            ),
        ]),
        if (firstObserved != null && lastObserved != null) ...[
          if (!partial) const SizedBox(height: 4),
          Text(
              '${text('已读记录时间', 'Loaded records')} · ${_observationTimeRange(context, firstObserved!, lastObserved!)}',
              style: muted),
        ],
        if (scope != null) scope!,
      ],
    );
  }
}

class _OrdinaryObservationRecord extends StatelessWidget {
  const _OrdinaryObservationRecord({required this.event});
  final TargetRawEventView event;
  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final stage = switch (event.stage) {
      'started' => text('开始尝试', 'Attempt started'),
      'completed' => text('适配器调用结束', 'Adapter call completed'),
      'settled' => text('尝试结束', 'Attempt settled'),
      'cancel_requested' => text('已请求取消', 'Cancellation requested'),
      _ => text('阶段未确认', 'Stage unconfirmed'),
    };
    final outcome = event.stage == 'cancel_requested'
        ? text(
            '此条记录为取消请求，最终结果见后续记录。',
            'This row records a cancellation request; check later rows for the final outcome.',
          )
        : switch (event.dialOutcome) {
            'returned_connection' => text(
                '适配器返回连接对象',
                'Adapter returned a connection object',
              ),
            'returned_packet_connection' => text(
                '适配器返回 UDP 关联',
                'Adapter returned a UDP association',
              ),
            'failed' => text('适配器调用失败', 'Adapter call failed'),
            'cancelled' => text('适配器调用已取消', 'Adapter call cancelled'),
            'deadline' => text('适配器调用期限已到', 'Adapter call deadline reached'),
            _ => text(
                '此阶段未记录适配器结果',
                'No adapter result was recorded at this stage',
              ),
          };
    final failure = switch (event.errorClass) {
      '' => text('未记录失败原因', 'No failure reason recorded'),
      'cancelled' => text('调用已取消', 'Call cancelled'),
      'deadline' => text('调用期限已到', 'Call deadline reached'),
      'connection_refused' => text('连接被拒绝', 'Connection refused'),
      'network_unreachable' => text('报告网络不可达', 'Network reported unreachable'),
      'permission_denied' => text('权限被拒绝', 'Permission denied'),
      'connection_reset' => text('连接被重置', 'Connection reset'),
      'end_of_stream' => text('数据流已结束', 'End of stream'),
      'unsupported' => text('适配器不支持此操作', 'Adapter operation unsupported'),
      'proxy_connect_rejected' => text(
          '代理拒绝 CONNECT 请求',
          'Proxy rejected CONNECT',
        ),
      'dns_timeout' => text('解析超时', 'DNS resolution timed out'),
      'dns_failure' => text('解析失败', 'DNS resolution failed'),
      'timeout' => text('网络调用超时', 'Network call timed out'),
      'missing_connection' => text(
          '适配器未返回连接对象',
          'Adapter returned no connection',
        ),
      _ => text('原因未分类', 'Reason unclassified'),
    };
    final observedMs = _ordinaryObservedUnixMs(event);
    final used = targetVisitUsedExit(event);
    final failed =
        event.dialOutcome == 'failed' || event.dialOutcome == 'deadline';
    final detail = used
        ? targetRouteName(context, event.actualAdapter)
        : failed
            ? event.errorClass.isEmpty
                ? outcome
                : failure
            : null;
    final accent = failed
        ? NetPilotTheme.problem
        : used
            ? (event.actualAdapter == 'DIRECT'
                ? NetPilotTheme.healthy
                : NetPilotTheme.brand)
            : NetPilotTheme.graphMuted;
    final theme = Theme.of(context).textTheme;
    return DecoratedBox(
      key: ObjectKey(event),
      decoration: const BoxDecoration(
        border: Border(top: BorderSide(color: NetPilotTheme.hairline)),
      ),
      child: ExpansionTile(
        key: const Key('target-observation-expand'),
        shape: const Border(),
        collapsedShape: const Border(),
        tilePadding: EdgeInsets.zero,
        childrenPadding: const EdgeInsets.only(bottom: 6),
        expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
        title: Row(
          children: [
            Icon(
              failed
                  ? Icons.error_outline_rounded
                  : used
                      ? Icons.route_outlined
                      : Icons.timeline_rounded,
              color: accent,
              size: 17,
            ),
            const SizedBox(width: 7),
            Expanded(
              child: Text.rich(TextSpan(
                text: stage,
                style: theme.titleSmall,
                children: [
                  if (detail != null)
                    TextSpan(
                        text: ' · $detail',
                        style: theme.titleSmall?.copyWith(color: accent)),
                ],
              )),
            ),
          ],
        ),
        subtitle: observedMs == null
            ? null
            : Text(targetTimestamp(context, observedMs),
                style: theme.labelSmall
                    ?.copyWith(color: NetPilotTheme.graphMuted)),
        children: [
          _ObservationFields(
              event: event, outcome: outcome, failure: failure, failed: failed),
        ],
      ),
    );
  }
}

/// Details and raw strings should only be built for the row the user opens.
class _ObservationFields extends StatelessWidget {
  const _ObservationFields(
      {required this.event,
      required this.outcome,
      required this.failure,
      required this.failed});
  final TargetRawEventView event;
  final String outcome, failure;
  final bool failed;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context).textTheme;
    final meta = event.ordinaryObservation!;
    String text(String zh, String en) => targetText(context, zh, en);
    final resolution = switch (event.resolutionKind) {
      'concrete_rule' => text('实际运行规则命中', 'Runtime rule matched'),
      'profile_fallback' => context.t.firstMatchRuleTarget,
      'unmatched' => text('未匹配到运行规则', 'No runtime rule matched'),
      'engine_mode' => text('按引擎模式选路', 'Engine mode routing'),
      'special_proxy' => text('使用指定代理', 'Specified proxy routing'),
      '' => text('解析类别未记录', 'Resolution category not recorded'),
      _ => text('解析类别待识别', 'Unrecognized resolution category'),
    };
    final ruleIndex = event.ruleIndex;
    final String rulePosition;
    if (!event.ruleIndexKnown || ruleIndex == null) {
      rulePosition = text('未记录', 'Not recorded');
    } else if (event.ruleSpace == 'main') {
      rulePosition = text(
        '主规则表第 ${ruleIndex + 1} 项（运行时索引 $ruleIndex）',
        'Main runtime table entry ${ruleIndex + 1} (index $ruleIndex)',
      );
    } else if (event.ruleSpace.startsWith('sub:') &&
        event.ruleSpace.length > 4) {
      final name = event.ruleSpace.substring(4);
      rulePosition = text(
        '子规则表 $name 第 ${ruleIndex + 1} 项（运行时索引 $ruleIndex）',
        'Runtime subtable $name entry ${ruleIndex + 1} (index $ruleIndex)',
      );
    } else if (event.ruleSpace.isEmpty) {
      rulePosition = text(
        '运行时索引 $ruleIndex（规则表未记录）',
        'Runtime index $ruleIndex (table not recorded)',
      );
    } else {
      rulePosition = text(
        '运行规则表 ${event.ruleSpace}，索引 $ruleIndex（表类型待识别）',
        'Runtime table ${event.ruleSpace}, index $ruleIndex (table type unrecognized)',
      );
    }
    final absent = text('未记录', 'Not recorded');

    Widget field(String title, String value) => Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Text.rich(
            TextSpan(
              style: theme.bodySmall?.copyWith(color: NetPilotTheme.graphMuted),
              children: [
                TextSpan(text: '$title: '),
                TextSpan(
                    text: value,
                    style: theme.labelMedium?.copyWith(
                      color: value == absent
                          ? NetPilotTheme.graphMuted
                          : NetPilotTheme.ink,
                    )),
              ],
            ),
          ),
        );
    const divider = Divider(height: 16, color: NetPilotTheme.hairline);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Container(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
          decoration: BoxDecoration(
            color: NetPilotTheme.fieldSurface,
            borderRadius: BorderRadius.circular(14),
          ),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            field(text('原出口', 'Original outbound'),
                event.originalAdapter.isEmpty ? absent : event.originalAdapter),
            field(
                targetVisitUsedExit(event)
                    ? text('实际出口', 'Actual outbound')
                    : text('适配器报告出口', 'Adapter-reported outbound'),
                event.actualAdapter.isEmpty ? absent : event.actualAdapter),
            field(text('适配器结果', 'Adapter result'), outcome),
            if (failed || event.errorClass.isNotEmpty)
              field(text('失败类别', 'Failure category'), failure),
            if (meta.matchedDatagram) ...[
              field(text('匹配的 UDP 对端', 'Matched UDP peer'),
                  formatHostPort(meta.peerIp, meta.peerPort)),
              field(text('发送 / 接收字节', 'Sent / received bytes'),
                  '${meta.sentBytes} / ${meta.receivedBytes}'),
            ],
            divider,
            field(text('路由解析', 'Routing resolution'), resolution),
            field(text('匹配规则类型', 'Matched rule type'),
                targetMatchedRuleType(context, event.ruleType)),
            field(text('规则位置', 'Rule position'), rulePosition),
            if (event.ruleType == 'RuleSet')
              field(
                  text('规则集名称', 'Rule set name'),
                  event.ruleProviderName.isEmpty
                      ? absent
                      : event.ruleProviderName),
            field(text('当时配置来源', 'Configuration source at observation'),
                targetConfigurationSource(context, meta)),
            divider,
            field('UID', meta.uid?.toString() ?? text('未知', 'Unknown')),
            field(text('来源捕获有效至', 'Source capture valid until'),
                targetTimestamp(context, meta.validUntilUnixMs)),
            field(text('诊断读取有效至', 'Diagnostic read valid until'),
                targetTimestamp(context, meta.diagnosticUntilUnixMs)),
          ]),
        ),
        ExpansionTile(
          shape: const Border(),
          collapsedShape: const Border(),
          tilePadding: const EdgeInsets.symmetric(horizontal: 8),
          expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
          title: Text(text('查看原始观察字段', 'Inspect observation fields'),
              style: theme.labelLarge?.copyWith(color: NetPilotTheme.brand)),
          children: [
            _RawObservationFields(event: event),
            Text(text(
              '规则位置取自当时的运行表，不对应 YAML 行号。未补推缺失字段，未记录规则集内部条目。',
              'Positions refer to the runtime table, not YAML lines. Missing values are never inferred. Inner rule-set entries are not recorded.',
            )),
            Text(text(
              '有效期表示可读取时间，容量不足时记录可能提前移除。',
              'The validity dates bound access to these records. Storage limits may remove them sooner.',
            )),
          ],
        ),
      ],
    );
  }
}

class _RawObservationFields extends StatelessWidget {
  const _RawObservationFields({required this.event});
  final TargetRawEventView event;
  @override
  Widget build(BuildContext context) {
    final meta = event.ordinaryObservation!;
    final theme = Theme.of(context).textTheme;
    String text(String zh, String en) => targetText(context, zh, en);
    String value(String raw) => raw.isEmpty ? 'not recorded' : raw;
    Widget group(String title, List<String> lines) => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(title, style: theme.titleSmall),
            const SizedBox(height: 4),
            SelectableText(lines.join('\n'),
                style: theme.bodySmall?.copyWith(fontFamily: 'monospace')),
            const SizedBox(height: 12),
          ],
        );
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      group(text('连接阶段', 'Connection stage'), [
        'stage: ${event.stage}',
        'dial outcome: ${event.dialOutcome}',
        'disposition: ${event.disposition}',
        'failure: ${event.errorClass}',
        'adapter chain: ${event.chain.join(' → ')}',
        'started ns: ${event.startedUnixNs}',
        'observed ns: ${event.observedUnixNs}',
        'dial ended ns: ${event.endedUnixNs}',
      ]),
      group(text('规则匹配', 'Rule match'), [
        'resolution: ${event.resolutionKind}',
        'rule: ${event.ruleFingerprint}',
        'rule type: ${value(event.ruleType)}',
        'rule provider: ${value(event.ruleProviderName)}',
        'rule provider revision: ${value(event.ruleProviderRevision)}',
        'rule space: ${event.ruleSpace}',
        'rule index: ${event.ruleIndexKnown ? event.ruleIndex ?? 'not recorded' : 'not recorded'}',
      ]),
      group(text('配置来源', 'Configuration source'), [
        'configuration content SHA-256: ${meta.profileContentSha256}',
        'configuration revision: ${meta.configurationRevision}',
        'configuration source kind: ${value(meta.configurationSourceKind)}',
        'configuration source name: ${value(meta.configurationSourceName)}',
        'subscription URL SHA-256: ${value(meta.subscriptionUrlSha256)}',
      ]),
    ]);
  }
}
