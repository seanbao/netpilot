import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';

class RoutingPolicyWorkspace extends StatelessWidget {
  const RoutingPolicyWorkspace({
    super.key,
    required this.overview,
    required this.onOpenCustom,
    this.status,
    this.authorizationSummary,
    this.onOpenGrants,
    this.onOpenLearning,
    this.appScopeEntry,
  });

  final Widget overview;
  final Widget? status, authorizationSummary, appScopeEntry;
  final VoidCallback? onOpenGrants, onOpenLearning, onOpenCustom;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final zh = t.isZh;
    Widget entry(Key key, IconData icon, String title, String subtitle,
            VoidCallback? onTap) =>
        Card(
            margin: EdgeInsets.zero,
            child: ListTile(
                key: key,
                leading: Icon(icon),
                title: Text(title),
                subtitle: Text(subtitle),
                trailing: const Icon(Icons.chevron_right),
                onTap: onTap));
    final grants = entry(
        const Key('original-rule-enhancement-entry'),
        Icons.route_outlined,
        t.reroutingPermissionsTitle,
        zh
            ? '选择允许换线的规则、策略组或目标'
            : 'Choose rules, groups or targets that may reroute',
        onOpenGrants);
    final learning = entry(
        const Key('rules-enhancement-learning'),
        Icons.manage_history_rounded,
        zh ? '选路学习记录' : 'Routing learning records',
        zh ? '按目标查看或管理本机选路记录' : 'Inspect and manage local routing observations',
        onOpenLearning);
    return ExperiencePageContent(
        child: SingleChildScrollView(
      key: const Key('routing-overview'),
      padding: NetPilotLayout.pagePadding,
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        if (status != null) status!,
        ExperienceSectionHeading(
            zh ? '换线授权与安全边界' : 'Rerouting permissions and boundaries'),
        if (authorizationSummary != null) ...[
          authorizationSummary!,
          const SizedBox(height: 6)
        ],
        LayoutBuilder(builder: (context, box) {
          if (box.maxWidth >= 620 * MediaQuery.textScalerOf(context).scale(1)) {
            return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: grants),
              const SizedBox(width: 8),
              Expanded(child: learning),
            ]);
          }
          return Column(
              children: [grants, const SizedBox(height: 6), learning]);
        }),
        ExperienceSectionHeading(t.rankingPreference),
        Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Text(
                zh
                    ? '仅作用于上方已授权的规则、策略组或目标，不会自动放权。'
                    : 'Ranks candidates only for the rules, groups or targets authorized above. Selecting a preference grants no permission.',
                style: Theme.of(context).textTheme.bodySmall)),
        overview,
        const SizedBox(height: 8),
        entry(
            const Key('routing-custom-open'),
            Icons.tune,
            zh ? '高级自定义' : 'Advanced customization',
            zh
                ? '候选线路、选择顺序与详细参数'
                : 'Candidate paths, ordering and detailed parameters',
            onOpenCustom),
        if (appScopeEntry != null) ...[
          const SizedBox(height: 8),
          appScopeEntry!
        ],
      ]),
    ));
  }
}
