import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../home/routing_policy_presentation.dart';
import 'routing_grant_status.dart';
import 'routing_layout.dart';

class SmartRoutingStatusBanner extends StatelessWidget {
  const SmartRoutingStatusBanner({
    super.key,
    required this.config,
    required this.profileName,
    required this.paused,
    required this.connected,
    this.execution,
    this.source,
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
  final RouteAuthoritySourceView? source;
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
    final grantStatus = RoutingGrantStatus.maybeOf(context);
    final active = grantStatus?.active;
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
    final owner = source;
    final pending = native == null ||
        owner == null ||
        owner.profileId != config.profileId ||
        owner.ownerEpoch != native.ownerEpoch ||
        owner.artifactSha256 != native.artifactSha256 ||
        !native.installed ||
        !native.current ||
        native.scopeCount == 0 ||
        native.validUntilUnixMs <= DateTime.now().millisecondsSinceEpoch;
    final String summary;
    String? preference;
    Widget? action;
    if (paused) {
      summary = s('智能选路已暂停', 'Smart routing is paused');
      action = TextButton(
          onPressed: busy ? null : onResumeSmartRouting ?? onOpenCustom,
          child: Text(onResumeSmartRouting != null
              ? s('开启智能选路', 'Enable smart routing')
              : s('前往高级自定义恢复', 'Resume in advanced customization')));
    } else if (count == null) {
      summary = s('换线授权状态暂未确认', 'Rerouting permissions are unconfirmed');
    } else if (count == 0) {
      if (policy.kind != RoutingPolicyPresentationKind.unavailable) {
        preference = s('已选排序偏好「$name」', 'Selected preference “$name”');
      }
      final reviewCount = grantStatus?.reviewCount ?? 0;
      summary = reviewCount > 0
          ? s('配置已变更，$reviewCount 条选路授权待确认',
              'Profile changed · $reviewCount routing permissions need review')
          : s('尚未授权自动换线', 'No rerouting permissions saved');
      if (onOpenGrants != null) {
        action = FilledButton(
            key: const Key('smart-routing-authorize-cta'),
            onPressed: busy ? null : onOpenGrants,
            child: Text(reviewCount > 0
                ? s('查看授权', 'Review permissions')
                : s('去授权范围', 'Authorize scopes')));
      }
    } else if (!connected) {
      summary = s('已保存 $count 条授权 · 连接后查看加载状态',
          '$count saved · Connect this profile to check loading status');
    } else if (pending) {
      summary = s('已保存 $count 条授权 · 加载状态待确认',
          '$count saved · Loading status unconfirmed');
    } else {
      // The runtime reports loaded scopes, not which permissions were used.
      final ranking =
          policy.kind == RoutingPolicyPresentationKind.unavailable ||
                  policy.needsAttention
              ? s('请核对排序偏好', 'Check ranking preference')
              : name;
      summary = s('已授权 $count 条 · 本次加载 ${native.scopeCount} 条 · $ranking',
          '$count saved · ${native.scopeCount} loaded · $ranking');
    }
    final boundaries = [
      if (showBoundaryPills &&
          (active?.any((r) => r.permissions.withinOriginalGroup) ?? false))
        s('组内优选', 'Within group'),
      if (showBoundaryPills && (active?.any(permitsOtherGroups) ?? false))
        s('跨组', 'Across groups'),
      if (showBoundaryPills && crosses) s('跨直连代理', 'DIRECT / proxy'),
      if (races) s('并发尝试', 'Parallel attempts'),
    ];
    return ExperienceAnimatedSize(
        child: RoutingSummaryCard(
      icon: paused ? Icons.pause_circle_outline : Icons.alt_route_rounded,
      title: preference ?? summary,
      profileName: profileName,
      body: preference == null ? '' : summary,
      details: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        if (!paused && boundaries.isNotEmpty)
          Padding(
              padding: const EdgeInsets.only(top: 12),
              child: Wrap(spacing: 6, runSpacing: 4, children: [
                for (final label in boundaries)
                  ExperienceStatusPill(label: label),
              ])),
        if (mismatch) ...[
          const SizedBox(height: 8),
          Text(
              s('当前偏好为「$name」。也可在授权范围内优先比较吞吐量或响应时间。',
                  '“$name” is selected. You can also rank allowed paths by throughput or latency.'),
              key: const Key('smart-routing-mismatch'),
              style: Theme.of(context).textTheme.bodySmall),
          if (suggested != null && !busy)
            TextButton(
                key: const Key('smart-routing-mismatch-policy'),
                onPressed: () => onSelect(suggested),
                child: Text(s('切至「${t.policyName(suggested.ref.id)}」',
                    'Switch to ${t.policyName(suggested.ref.id)}'))),
        ],
        if (action != null) ...[
          const SizedBox(height: 14),
          action,
        ]
      ]),
    ));
  }
}
