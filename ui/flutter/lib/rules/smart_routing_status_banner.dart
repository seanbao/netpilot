import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../home/routing_policy_presentation.dart';
import 'routing_grant_status.dart';

class SmartRoutingStatusBanner extends StatelessWidget {
  const SmartRoutingStatusBanner({
    super.key,
    required this.config,
    required this.profileName,
    required this.paused,
    required this.connected,
    this.execution,
    required this.busy,
    required this.catalog,
    required this.onSelect,
    required this.onOpenGrants,
    required this.onOpenCustom,
    this.onResumeSmartRouting,
    this.showBoundaryPills = true,
  });

  final RuntimeConfigView config;
  final String profileName;
  final ScopedEnhancementExecutionStatusView? execution;
  final bool paused, connected, busy;
  final BuiltInPolicyCatalogView? catalog;
  final ValueChanged<BuiltInPolicyResolutionView> onSelect;
  final VoidCallback? onOpenGrants;
  final VoidCallback onOpenCustom;
  final VoidCallback? onResumeSmartRouting;
  final bool showBoundaryPills;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    String s(String zh, String en) => t.isZh ? zh : en;
    final active = RoutingGrantStatus.maybeOf(context)?.active;
    final policy = routingPolicyPresentation(config);
    final name = routingPolicyName(t, policy);
    final count = active?.length;
    final crosses = active?.any((r) =>
            r.permissions.directToProxy || r.permissions.proxyToDirect) ??
        false;
    final races = active?.any((r) => r.permissions.hedge) ?? false;
    final mismatch = !paused &&
        (crosses || races) &&
        isConservativeRoutingPolicy(policy.builtInId);
    final recommendations = catalog?.policies.where(
        (p) => p.compatibility == RoutingPolicyCompatibilityView.applicable);
    final suggested = recommendations
            ?.where((p) => p.ref.id == 'large-transfer-v1')
            .firstOrNull ??
        recommendations?.where((p) => p.ref.id == 'low-latency-v1').firstOrNull;
    final native = execution;
    final pending = native == null ||
        !native.installed ||
        !native.current ||
        native.scopeCount == 0 ||
        native.validUntilUnixMs <= DateTime.now().millisecondsSinceEpoch;
    final String summary;
    Widget? action;
    if (paused) {
      summary = s('智能选路已暂停 · 当前 100% 按原 YAML 规则执行',
          'Smart routing is paused · Original YAML routing is in effect');
      action = TextButton(
          onPressed: busy ? null : onResumeSmartRouting ?? onOpenCustom,
          child: Text(onResumeSmartRouting != null
              ? s('开启智能选路', 'Enable smart routing')
              : s('前往高级自定义恢复', 'Resume in advanced customization')));
    } else if (count == null) {
      summary = s('换线授权状态暂未确认', 'Rerouting permissions are unconfirmed');
    } else if (count == 0) {
      summary = policy.kind == RoutingPolicyPresentationKind.unavailable
          ? s('尚未授权换线范围 · 当前仍按原 YAML 执行',
              'No rerouting scope authorized · Original YAML routing is in effect')
          : s('已选排序偏好「$name」，但尚未授权换线范围 · 当前仍按原 YAML 执行',
              'Ranking preference: “$name” · No rerouting scope authorized. Original YAML routing is in effect.');
      if (onOpenGrants != null) {
        action = FilledButton(
            key: const Key('smart-routing-authorize-cta'),
            onPressed: busy ? null : onOpenGrants,
            child: Text(s('去授权范围', 'Authorize scopes')));
      }
    } else if (!connected) {
      summary = s('已保存 $count 条换线授权 · 连接这份配置后按「$name」排序',
          '$count rerouting scopes saved · Connect this profile to rank by “$name”');
    } else if (pending) {
      summary = s('已保存 $count 条换线授权 · 等待当前 VPN 会话加载',
          '$count rerouting scopes saved · Waiting for the current VPN session to apply them');
    } else if (policy.kind == RoutingPolicyPresentationKind.unavailable ||
        policy.needsAttention) {
      summary = s('已授权 $count 条范围 · 请核对当前排序偏好',
          '$count scopes authorized · Check the current ranking preference');
    } else {
      summary = s('智能选路生效中 · 已授权 $count 条范围 · 按「$name」排序',
          'Smart routing is active · $count scopes authorized · Ranked by “$name”');
    }
    final boundaries = [
      if (showBoundaryPills &&
          (active?.any((r) => r.permissions.withinOriginalGroup) ?? false))
        s('组内优选', 'Within group'),
      if (showBoundaryPills && (active?.any(permitsOtherGroups) ?? false))
        s('跨组', 'Across groups'),
      if (showBoundaryPills && crosses) s('跨直连代理', 'DIRECT / proxy'),
      if (races) s('握手竞速', 'Handshake racing'),
    ];
    return ExperienceAnimatedSize(
        child: ExperienceMessage(
      icon: paused ? Icons.pause_circle_outline : Icons.alt_route_rounded,
      tone: paused || count == null
          ? ExperienceTone.neutral
          : ExperienceTone.action,
      title: summary,
      body: profileName,
      action: action,
      details: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        if (!paused && boundaries.isNotEmpty)
          Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Wrap(spacing: 6, runSpacing: 4, children: [
                for (final label in boundaries)
                  ExperienceStatusPill(label: label),
              ])),
        if (mismatch) ...[
          const SizedBox(height: 8),
          Text(
              s('已开启跨界/竞速授权，但当前排序偏好为「$name」（偏保守或固定顺序）。可切换为「大流量」或「低延迟」以匹配你的授权意图。',
                  'Cross-boundary or race permissions are active, while the current ranking preference is “$name”. Consider switching to Large transfer or Low latency to match.'),
              key: const Key('smart-routing-mismatch'),
              style: Theme.of(context).textTheme.bodySmall),
          if (suggested != null && !busy)
            TextButton(
                key: const Key('smart-routing-mismatch-policy'),
                onPressed: () => onSelect(suggested),
                child: Text(s('切至「${t.policyName(suggested.ref.id)}」',
                    'Switch to ${t.policyName(suggested.ref.id)}'))),
        ],
      ]),
    ));
  }
}
