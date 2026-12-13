import 'dart:async';

import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/control_v1_transport.dart' show writePlatformClipboardText;
import '../bridge/target_evidence_models.dart';
import '../design/netpilot_haptics.dart';

String targetText(BuildContext context, String zh, String en) =>
    context.appLanguage == AppLanguage.zh ? zh : en;

String targetEndpoint(TargetIdentityView target) =>
    target.port == 0 ? target.value : formatHostPort(target.value, target.port);

Future<void> copyTargetEndpoint(BuildContext context, TargetIdentityView target,
    {NetPilotHaptics haptics = const NetPilotHaptics()}) async {
  unawaited(haptics.selection());
  var copied = false;
  try {
    await writePlatformClipboardText(targetEndpoint(target));
    copied = true;
  } catch (_) {
    // The platform may refuse a clipboard write when the app loses focus.
  }
  if (!context.mounted) return;
  final message = copied
      ? targetText(context, '已复制目标地址', 'Target copied')
      : targetText(context, '未能复制目标地址', 'Could not copy target');
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(message)));
}

String formatHostPort(String host, int port) =>
    '${host.contains(':') ? '[$host]' : host}:$port';

String targetAddressFamily(BuildContext context, String family) =>
    switch (family) {
      'any' => targetText(context, '任意地址族', 'Any IP family'),
      'ipv4' => 'IPv4',
      'ipv6' => 'IPv6',
      _ => family,
    };

String targetProtocol(BuildContext context, TargetIdentityView target) =>
    '${target.protocol.toUpperCase()} · ${targetAddressFamily(context, target.family)}';

/// A local, decorative mark for a domain. Never fetch a favicon for a record,
/// and keep the full endpoint in the surrounding row's accessible label.
class TargetDomainMark extends StatelessWidget {
  const TargetDomainMark({super.key, required this.host, this.size = 19});

  final String host;
  final double size;

  static const _palette = [
    Color(0xff1056d9),
    Color(0xff008677),
    Color(0xff7145c9),
    Color(0xffbc4155),
    Color(0xff0b2949),
  ];

  @override
  Widget build(BuildContext context) {
    final name =
        host.startsWith('www.') && host.length > 4 ? host.substring(4) : host;
    final color = _palette[
        name.codeUnits.fold<int>(0, (a, b) => a + b) % _palette.length];
    return ExcludeSemantics(
      child: name.isEmpty
          ? Icon(Icons.public_rounded, color: color, size: size)
          : Text(name.characters.first.toUpperCase(),
              textScaler: TextScaler.noScaling,
              style: TextStyle(
                  fontSize: size, fontWeight: FontWeight.w800, color: color)),
    );
  }
}

/// Keep the port together and the complete endpoint available to assistive
/// technology, independently of the visual host/metadata layout.
class TargetAddress extends StatelessWidget {
  const TargetAddress(
      {super.key,
      required this.target,
      this.style,
      this.showProtocol = true,
      this.inlineProtocol = false,
      this.observedPath});

  final TargetIdentityView target;
  final TextStyle? style;
  final bool showProtocol;
  final bool inlineProtocol;
  final String? observedPath;

  @override
  Widget build(BuildContext context) => Semantics(
      label: [
        '${targetEndpoint(target)} · ${targetProtocol(context, target)}',
        if (observedPath case final path?)
          '${targetText(context, '观察路径', 'Observed path')}: $path',
      ].join(' · '),
      excludeSemantics: true,
      child: DefaultTextStyle(
          style: Theme.of(context)
              .textTheme
              .bodySmall!
              .copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
          child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (observedPath case final path?) ...[
                  Text(target.value,
                      style: style ?? Theme.of(context).textTheme.titleMedium),
                  const SizedBox(height: 4),
                  Wrap(spacing: 10, runSpacing: 2, children: [
                    Text('${target.protocol.toUpperCase()} · ${target.port}',
                        softWrap: false),
                    Text(path),
                  ]),
                ] else
                  Wrap(
                      spacing: 10,
                      runSpacing: 4,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Text(target.value,
                            style: style ??
                                Theme.of(context).textTheme.titleMedium),
                        DecoratedBox(
                          decoration: BoxDecoration(
                            color:
                                Theme.of(context).colorScheme.surfaceContainer,
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 6, vertical: 1.5),
                            child: Text(
                              inlineProtocol && showProtocol
                                  ? '${target.protocol.toUpperCase()} · ${target.port}'
                                  : targetText(context, '端口 ${target.port}',
                                      'Port ${target.port}'),
                              softWrap: false,
                              style: Theme.of(context)
                                  .textTheme
                                  .labelSmall
                                  ?.copyWith(
                                    color: Theme.of(context)
                                        .colorScheme
                                        .onSurfaceVariant,
                                    fontWeight: FontWeight.w600,
                                  ),
                            ),
                          ),
                        ),
                      ]),
                if (showProtocol &&
                    (!inlineProtocol || target.family != 'any')) ...[
                  const SizedBox(height: 4),
                  Text(inlineProtocol
                      ? targetAddressFamily(context, target.family)
                      : target.family == 'any'
                          ? target.protocol.toUpperCase()
                          : targetProtocol(context, target)),
                ],
              ])));
}

String targetTimestamp(BuildContext context, int unixMs) {
  if (unixMs <= 0) return targetText(context, '未记录时间', 'Time not recorded');
  final time = DateTime.fromMillisecondsSinceEpoch(unixMs).toLocal();
  String pad(int value) => value.toString().padLeft(2, '0');
  return '${time.year}-${pad(time.month)}-${pad(time.day)} ${pad(time.hour)}:${pad(time.minute)}:${pad(time.second)}';
}

String targetMatchedRuleTitle(BuildContext context, String kind, String value) {
  final label = targetMatchedRuleType(context, kind);
  return value.isEmpty ? label : '$label $value';
}

/// A historical Native rule type. It is never inferred from today's catalog,
/// the rule's position, or its fingerprint.
String targetMatchedRuleType(BuildContext context, String type) =>
    switch (type.toUpperCase().replaceAll('-', '')) {
      '' => targetText(context, '未记录', 'Not recorded'),
      'DOMAIN' => targetText(context, '精确域名', 'Exact domain'),
      'DOMAINSUFFIX' => targetText(context, '域名后缀', 'Domain suffix'),
      'DOMAINKEYWORD' => targetText(context, '域名关键字', 'Domain keyword'),
      'DOMAINREGEX' => targetText(context, '域名正则', 'Domain regular expression'),
      'DOMAINWILDCARD' => targetText(context, '域名通配', 'Domain wildcard'),
      'GEOSITE' => targetText(context, '站点分类', 'Site category'),
      'GEOIP' => targetText(context, 'IP 地域', 'IP geography'),
      'SRCGEOIP' => targetText(context, '源 IP 地域', 'Source IP geography'),
      'IPASN' => targetText(context, '目标 ASN', 'Destination ASN'),
      'SRCIPASN' => targetText(context, '源 ASN', 'Source ASN'),
      'IPCIDR6' => targetText(context, 'IPv6 网段', 'IPv6 network'),
      'IPCIDR' => targetText(context, '目标 IP 网段', 'Destination IP range'),
      'SRCIPCIDR' => targetText(context, '源 IP 网段', 'Source IP range'),
      'IPSUFFIX' => targetText(context, '目标 IP 后缀', 'Destination IP suffix'),
      'SRCIPSUFFIX' => targetText(context, '源 IP 后缀', 'Source IP suffix'),
      'SRCPORT' => targetText(context, '源端口', 'Source port'),
      'DSTPORT' => targetText(context, '目标端口', 'Destination port'),
      'INPORT' => targetText(context, '入站端口', 'Inbound port'),
      'DSCP' => targetText(context, '流量类别', 'Traffic class'),
      'INUSER' => targetText(context, '入站用户', 'Inbound user'),
      'INNAME' => targetText(context, '入站名称', 'Inbound name'),
      'INTYPE' => targetText(context, '入站类型', 'Inbound type'),
      'PROCESSNAME' => targetText(context, '进程名', 'Process name'),
      'PROCESSPATH' => targetText(context, '进程路径', 'Process path'),
      'PROCESSNAMEREGEX' =>
        targetText(context, '进程名正则', 'Process name pattern'),
      'PROCESSPATHREGEX' =>
        targetText(context, '进程路径正则', 'Process path pattern'),
      'PROCESSNAMEWILDCARD' =>
        targetText(context, '进程名通配', 'Process name wildcard'),
      'PROCESSPATHWILDCARD' =>
        targetText(context, '进程路径通配', 'Process path wildcard'),
      'REMATCHNAME' => targetText(context, '名称重匹配', 'Name rematch'),
      'NETWORK' => targetText(context, '网络协议', 'Network protocol'),
      'UID' => targetText(context, '用户 ID', 'User ID'),
      'MATCH' || 'FINAL' => targetText(context, '其余流量', 'Remaining traffic'),
      'RULESET' => targetText(context, '规则集', 'Rule set'),
      'SUBRULES' => targetText(context, '子规则', 'Subrules'),
      'AND' => targetText(context, '逻辑与', 'Logical AND'),
      'OR' => targetText(context, '逻辑或', 'Logical OR'),
      'NOT' => targetText(context, '逻辑非', 'Logical NOT'),
      'UNKNOWN' => targetText(context, '类型未识别', 'Unrecognized type'),
      _ => targetText(context, '未识别的规则类型', 'Unrecognized rule type'),
    };

String targetConfigurationSource(
    BuildContext context, OrdinaryTargetObservationView observation) {
  return switch (observation.configurationSourceKind) {
    'file' => observation.configurationSourceName.isEmpty
        ? targetText(
            context, '文件导入 · 文件名未记录', 'File import · name not recorded')
        : '${targetText(context, '文件导入', 'File import')} · ${observation.configurationSourceName}',
    'subscription' => targetText(context, '订阅', 'Subscription'),
    _ => targetText(context, '未记录', 'Not recorded'),
  };
}

String targetLevel(BuildContext context, String level) => switch (level) {
      'dns' => targetText(context, '解析', 'DNS resolution'),
      'dial' => targetText(context, '拨号', 'Adapter dial'),
      'bidirectional' => targetText(context, '双向数据', 'Bidirectional data'),
      'tls' => targetText(context, 'TLS 验证', 'TLS verification'),
      'http' => targetText(context, 'HTTP 验证', 'HTTP verification'),
      'application' => targetText(context, '应用结果', 'Application result'),
      _ => targetText(context, '未识别的证据层级', 'Unrecognized evidence level'),
    };

String targetOutcome(BuildContext context, TargetEvidenceDetailView detail) {
  if (detail.observation == null && detail.rawEvent != null) {
    return targetText(context, '历史尝试记录 · 不用于当前学习',
        'Historical attempt · excluded from current learning');
  }
  final outcome = detail.observation?.outcome;
  if (outcome == 'failure') {
    return targetText(context, '本层失败', 'Failed at this layer');
  }
  if (outcome == 'cancelled') return targetText(context, '已取消', 'Cancelled');
  if (outcome != 'success') {
    return targetText(context, '结果未确认', 'Outcome unconfirmed');
  }
  return switch (detail.level) {
    'dns' => targetText(context, '取得解析结果', 'Resolution result obtained'),
    'dial' =>
      targetText(context, '适配器已返回连接对象', 'Adapter returned a connection object'),
    'bidirectional' =>
      targetText(context, '观察到双向数据', 'Bidirectional data observed'),
    'tls' => targetText(context, '该项 TLS 验证通过', 'This TLS check passed'),
    'http' => targetText(context, '该项 HTTP 验证通过', 'This HTTP check passed'),
    'application' =>
      targetText(context, '该项应用任务已确认', 'This application task was confirmed'),
    _ => targetText(context, '本层报告通过', 'Reported success at this layer'),
  };
}

String targetEvidenceBoundary(BuildContext context, String level) =>
    switch (level) {
      'dns' => targetText(context, '解析结果不能确认目标服务可用。',
          'A DNS result does not confirm service availability.'),
      'dial' => targetText(context, '连接对象返回不代表远端 TCP 握手、TLS、HTTP 或网站访问成功。',
          'A returned connection object does not confirm a remote TCP handshake, TLS, HTTP, or successful website access.'),
      'bidirectional' => targetText(context, '双向流量不能确认收到有效业务内容。',
          'Two-way traffic does not confirm valid application content.'),
      'tls' => targetText(context, '仅确认这项握手与身份检查，不代表网页内容可用。',
          'This only covers the recorded handshake and identity check, not page content.'),
      'http' => targetText(context, '仅确认指定验证请求，不代表登录、提交或播放等用户任务成功。',
          'This covers the specified check, not a login, submission, playback, or another user task.'),
      'application' => targetText(context, '仅适用于记录中的具体任务，不推广到其他请求。',
          'This applies only to the recorded task, not other requests.'),
      _ => targetText(context, '该证据不足以确认目标可用。',
          'This evidence cannot confirm target availability.'),
    };

String targetSource(BuildContext context, String source) => switch (source) {
      'passive' => targetText(context, '被动观察', 'Passive observation'),
      'active_probe' => targetText(context, '主动验证', 'Active verification'),
      'application_feedback' =>
        targetText(context, '应用反馈', 'Application feedback'),
      _ => targetText(context, '来源未确认', 'Source unconfirmed'),
    };

/// Scope freshness and evidence strength are independent facts.
class TargetScopeMessage extends StatelessWidget {
  const TargetScopeMessage(
      {super.key,
      required this.page,
      this.compact = false,
      this.summary,
      this.listSummary = false});
  final bool listSummary;
  final Widget? summary;
  final bool compact;
  final TargetEvidencePageView page;

  @override
  Widget build(BuildContext context) {
    // Page flags describe the global learning snapshot. A different Profile's
    // snapshot may coexist with these actual ordinary rows without a scope.
    final ordinaryWithoutLearningScope = page.scopeStatus == 'uninitialized' &&
        page.scope == null &&
        page.items.any((item) => item.observationOnly);
    if (page.observationOnly) {
      final limited = page.retention.capacitySaturated ||
          page.retention.historyTrimmed ||
          page.retention.rawRetentionSaturated;
      if (compact && listSummary) {
        final caption = [
          if (!page.currentNetworkVerified)
            targetText(context, '网络未核对', 'Network unverified')
          else
            targetText(context, '仅记录连接', 'Connections only'),
          if (limited)
            targetText(context, '记录可能不完整', 'Records may be incomplete'),
        ].join(' · ');
        final theme = Theme.of(context);
        return ExpansionTile(
          key: const Key('target-scope-message'),
          tilePadding: const EdgeInsets.symmetric(horizontal: 4),
          minTileHeight: 48,
          visualDensity: VisualDensity.compact,
          shape: const Border(),
          collapsedShape: const Border(),
          title: Row(children: [
            Icon(Icons.info_outline_rounded,
                size: 16, color: theme.colorScheme.onSurfaceVariant),
            const SizedBox(width: 7),
            Expanded(
                child: Text(caption,
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: theme.colorScheme.onSurfaceVariant))),
          ]),
          childrenPadding: const EdgeInsets.fromLTRB(4, 0, 8, 12),
          expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
                targetText(context, '连接记录无法确认应用是否访问成功。请在原应用中核实。',
                    'A connection does not confirm access. Check in the app.'),
                style: theme.textTheme.bodySmall),
            if (limited)
              Text(
                  targetText(context, '部分较早的记录可能已移除。',
                      'Older records may have been removed.'),
                  style: theme.textTheme.bodySmall),
          ],
        );
      }
      if (compact) {
        return Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Text(
            [
              targetText(context, '原配置观察', 'Original-route observations'),
              if (!page.currentNetworkVerified)
                targetText(context, '网络待核对', 'Network unverified'),
              targetText(context, '应用访问待确认', 'App access unconfirmed'),
              if (limited)
                targetText(context, '记录可能不完整', 'Records may be incomplete'),
            ].join(' · '),
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
          ),
        );
      }
      return Padding(
          padding: const EdgeInsets.all(12),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Text(targetText(
                context,
                '仅观察 · 原配置行为。这里保留原生连接事实，不代表已改善线路、当前网络已核对或 TLS/HTTP/应用成功。',
                'Observation only · original configuration behavior. Native connection facts do not mean routing was improved, the current network was verified, or TLS/HTTP/application succeeded.')),
            if (limited)
              Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(targetText(
                      context,
                      '记录可能不完整。容量限制或历史裁剪可能使较早记录不再保留，这不是完整访问历史。',
                      'Records may be incomplete. Capacity limits or history trimming may remove earlier records; this is not a complete access history.'))),
          ]));
    }
    final (title, body) = switch (page.scopeStatus) {
      'current' when page.currentNetworkVerified => (
          targetText(
              context, '读取时网络范围已核对', 'Network scope verified at read time'),
          targetText(context, '这是读取时的配置与网络快照。切换网络后请重新读取；各项结果受检查范围与有效期限制。',
              'This snapshot matched the configuration and network when read. Reload after a network change; each result is limited to its check and expiry.')
        ),
      'disabled' => (
          targetText(context, '目标兜底已关闭', 'Target fallback is off'),
          targetText(context, '后续连接遵守当前配置。没有记录不代表所有目标都正常。',
              'New connections follow the current configuration. No records does not mean every target is working.')
        ),
      'uninitialized' when ordinaryWithoutLearningScope => (
          targetText(context, '已有普通观察，尚无目标学习范围',
              'Ordinary observations are available; no target learning scope'),
          targetText(
              context,
              '这份快照未提供目标学习范围，但已读取原配置的普通观察。这些记录不代表已改善线路、当前网络可用或 TLS/HTTP/应用成功。',
              'This snapshot provides no target learning scope, but ordinary observations of the original profile behavior are loaded. They do not establish improved routing, current network availability or TLS/HTTP/application success.')
        ),
      'uninitialized' => (
          targetText(context, '还没有目标学习范围', 'No target learning scope yet'),
          targetText(context, '尚未取得可用于展示的目标记录。可以查看系统诊断。',
              'Target records are not available yet. Connection and system diagnostics are still available.')
        ),
      'stale_configuration' => (
          targetText(context, '记录属于先前配置',
              'Records belong to an earlier configuration'),
          targetText(context, '不能把这些记录作为当前选路结果。请重新读取并核对配置。',
              'These records cannot describe current routing. Reload and check the configuration.')
        ),
      'network_changed' => (
          targetText(context, '网络范围已变化', 'Network scope changed'),
          targetText(context, '这里保留的是先前网络记录，不能证明当前网络可用。',
              'These are retained records from an earlier network; they do not prove current availability.')
        ),
      _ => (
          targetText(context, '保留的目标记录', 'Retained target records'),
          targetText(context, '当前物理网络尚未核对。这些是所示配置范围内的保留证据，不能当作当前网络的访问结果。',
              'The current physical network has not been verified. These are retained facts for the displayed configuration scope, not current-network access results.')
        ),
    };
    final hint = switch (page.scopeStatus) {
      'current' when page.currentNetworkVerified => targetText(
          context,
          '每项记录只说明已检查的部分，展开查看范围与时间。',
          'Each record covers only what was checked. Expand for scope and time.'),
      'disabled' => targetText(context, '后续连接遵守当前配置。',
          'New connections follow the current configuration.'),
      'uninitialized' when ordinaryWithoutLearningScope => targetText(
          context,
          '已读取普通观察 · 这份快照无目标学习范围',
          'Ordinary observations loaded · no learning scope in this snapshot'),
      'uninitialized' => targetText(
          context, '尚未取得目标记录。', 'Target records are not available yet.'),
      'stale_configuration' => targetText(context, '这些记录不代表当前配置。',
          'These records do not describe the current configuration.'),
      'network_changed' => targetText(context, '这些记录不代表当前网络。',
          'These records do not describe the current network.'),
      _ => targetText(context, '记录所属网络未核对', 'Network unverified'),
    };
    final limited = page.retention.capacitySaturated ||
        page.retention.historyTrimmed ||
        page.retention.rawRetentionSaturated;
    final partialHint = page.scopeStatus == 'retained'
        ? targetText(context, '网络未核对 · 记录可能不完整',
            'Current network unverified · Records may be incomplete')
        : targetText(context, '记录可能不完整，展开查看范围',
            'Records may be incomplete. Expand to view scope.');
    final content = ExpansionTile(
      key: const Key('target-scope-message'),
      shape: const Border(),
      collapsedShape: const Border(),
      visualDensity: compact ? VisualDensity.compact : VisualDensity.standard,
      minTileHeight: 48,
      tilePadding: EdgeInsets.symmetric(
          horizontal: compact ? 0 : 12, vertical: compact ? 0 : 4),
      showTrailingIcon: summary == null,
      title: summary ??
          Text(compact ? (limited ? partialHint : hint) : title,
              style: compact ? Theme.of(context).textTheme.bodySmall : null),
      subtitle: compact ? null : Text(limited ? partialHint : hint),
      childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (compact) Text(title, style: Theme.of(context).textTheme.titleSmall),
        Text(
            '$body\n${targetText(context, '快照时间：', 'Snapshot: ')}${targetTimestamp(context, page.snapshotUnixMs)}'),
        if (limited)
          Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(targetText(context, '容量限制或历史裁剪可能使较早记录不再保留。这不是完整访问历史。',
                  'Capacity limits or history trimming may remove earlier records. This is not a complete access history.')))
      ],
    );
    return content;
  }
}
