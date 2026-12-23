import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../design/atlas_sections.dart';
import '../design/experience_components.dart';
import 'routing_layout.dart';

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
    final theme = Theme.of(context);
    final grants = AtlasEntry(
      buttonKey: const Key('original-rule-enhancement-entry'),
      identifier: 'netpilot.routing.permissions',
      icon: Icons.verified_user_outlined,
      title: t.reroutingPermissionsTitle,
      description: zh
          ? '选择允许换线的规则、策略组或目标'
          : 'Choose rules, groups or targets that may reroute',
      onPressed: onOpenGrants,
    );
    final learning = AtlasEntry(
      buttonKey: const Key('rules-enhancement-learning'),
      icon: Icons.manage_history_rounded,
      title: zh ? '选路学习记录' : 'Routing learning records',
      description: zh
          ? '按目标查看或管理本机选路记录'
          : 'Inspect and manage local routing observations',
      onPressed: onOpenLearning,
    );
    final custom = AtlasEntry(
      buttonKey: const Key('routing-custom-open'),
      icon: Icons.tune_rounded,
      title: zh ? '高级自定义' : 'Advanced customization',
      description: zh
          ? '候选线路、选择顺序与详细参数'
          : 'Candidate paths, ordering and detailed parameters',
      onPressed: onOpenCustom,
    );
    return ExperiencePageContent(
      child: LayoutBuilder(builder: (context, constraints) {
        final layout = AtlasPageLayout(constraints.maxWidth);
        final gap = SizedBox(height: layout.gap);
        final ranking = Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            layout.group(context, [grants, learning],
                title:
                    zh ? '换线授权与安全边界' : 'Rerouting permissions and boundaries'),
            gap,
            Material(
              color: theme.colorScheme.surfaceContainerLowest,
              borderRadius: BorderRadius.circular(layout.radius),
              clipBehavior: Clip.antiAlias,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: EdgeInsets.fromLTRB(layout.cardInset,
                        layout.cardVertical, layout.cardInset, 0),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Semantics(
                            header: true,
                            child: Text(t.rankingPreference,
                                style: theme.textTheme.titleMedium
                                    ?.copyWith(fontSize: 16, height: 1.44))),
                        const SizedBox(height: 6),
                        Text(
                          zh
                              ? '仅作用于上方已授权的规则、策略组或目标，不会自动放权。'
                              : 'Ranks candidates only for the rules, groups or targets authorized above. Selecting a preference grants no permission.',
                          style: theme.textTheme.bodySmall?.copyWith(
                              height: 1.5,
                              color: theme.colorScheme.onSurfaceVariant),
                        ),
                      ],
                    ),
                  ),
                  CardTheme(
                    data: const CardThemeData(
                      color: Colors.transparent,
                      elevation: 0,
                      shape: RoundedRectangleBorder(),
                    ),
                    child: overview,
                  ),
                  Padding(
                    padding: EdgeInsets.fromLTRB(
                        layout.cardInset, 0, layout.cardInset, 8),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [const Divider(height: 1), custom],
                    ),
                  ),
                ],
              ),
            ),
          ],
        );
        final summary = Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (status != null) status!,
            if (authorizationSummary != null) ...[
              if (status != null) gap,
              authorizationSummary!,
            ],
            if (appScopeEntry != null) ...[
              gap,
              CardTheme(
                data: CardThemeData(
                  color: theme.colorScheme.surfaceContainerLowest,
                  elevation: 0,
                  shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(layout.radius)),
                ),
                child: ListTileTheme.merge(
                  iconColor: theme.colorScheme.primary,
                  minTileHeight: 62,
                  titleTextStyle:
                      theme.textTheme.titleMedium?.copyWith(fontSize: 15),
                  child: appScopeEntry!,
                ),
              ),
            ],
          ],
        );
        return SingleChildScrollView(
          key: const Key('routing-overview'),
          padding: layout.padding.copyWith(top: layout.gap),
          child: status == null &&
                  authorizationSummary == null &&
                  appScopeEntry == null
              ? ranking
              : RoutingColumns(primary: summary, secondary: ranking),
        );
      }),
    );
  }
}
