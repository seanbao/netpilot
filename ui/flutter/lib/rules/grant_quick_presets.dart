part of 'enhancement_grants_page.dart';

enum _GrantPreset { safe, fastest, custom }

const _nonProxyExits = {
  'DIRECT',
  'GLOBAL',
  'REJECT',
  'REJECT-DROP',
  'PASS',
  'COMPATIBLE',
  'DNS',
  'RE-MATCH'
};

bool _eligibleGroup(pb.EnhancementGrantGroupChoice group) =>
    group.name.isNotEmpty &&
    group.effectiveMemberCount > 0 &&
    !_nonProxyExits.contains(group.name.toUpperCase());

bool _eligibleProxyBackup(pb.EnhancementGrantGroupChoice group) =>
    _eligibleGroup(group) &&
    !_nonProxyExits.contains(group.rawSelected.toUpperCase());

// For a reviewed MATCH,DIRECT group, the selected member need not itself
// be a proxy. The native planner qualifies each sibling before use.
bool _eligibleMatchBackup(pb.EnhancementGrantGroupChoice group) =>
    _eligibleScopedGroup(group) &&
    (group.effectiveMemberCount > 1 ||
        !_nonProxyExits.contains(group.rawSelected.toUpperCase()));

bool _dailyFailoverGroup(pb.EnhancementGrantGroupChoice group) =>
    _eligibleScopedGroup(group) && group.effectiveMemberCount >= 2;

// A reviewed group can exceed the per-flow candidate budget. Native keeps the
// actual original and authorized alternatives within that budget. Its scoped
// group inspection supports up to 64 published members.
bool _eligibleScopedGroup(pb.EnhancementGrantGroupChoice group) =>
    _eligibleGroup(group) &&
    group.effectiveMemberCount <= 64 &&
    switch (group.kind) {
      'Selector' => group.selectionMode == 'selector',
      'URLTest' ||
      'Fallback' =>
        group.selectionMode == 'native_auto' && group.rawSelected.isEmpty,
      _ => false,
    };

pb.EnhancementGrantGroupChoice? _preferredGroup(
    Iterable<pb.EnhancementGrantGroupChoice> groups) {
  final eligible = groups.where(_eligibleGroup);
  return eligible.singleOrNull ??
      eligible.where((g) => g.kind.toLowerCase() == 'selector').firstOrNull;
}

bool _canReviewRule(pb.EnhancementGrantRuleChoice rule) =>
    rule.descriptorKnown &&
    !rule.disabled &&
    rule.disposition == 'route' &&
    rule.originalAdapter.isNotEmpty &&
    rule.adapterKind.isNotEmpty &&
    (rule.originalAdapter != 'DIRECT' ||
        !rule.adapterIsGroup && rule.adapterKind.toLowerCase() == 'direct');

class _GrantRankingContext extends StatelessWidget {
  const _GrantRankingContext(
      {required this.name, required this.mismatch, required this.onOpen});
  final String name;
  final bool mismatch;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    return ExperienceInfoStrip(
        child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(zh
            ? '当前全局排序偏好：「$name」· 授权仅决定允许换线的范围与边界'
            : 'Current ranking preference: “$name” · Permissions only control scope and boundaries'),
        if (mismatch)
          Wrap(
              spacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(
                    zh
                        ? '当前排序偏好偏保守，如需更快吞吐/低延迟可前往调整'
                        : 'This preference is conservative. Adjust it for higher throughput or lower latency.',
                    style: Theme.of(context).textTheme.bodySmall),
                if (onOpen != null)
                  TextButton(
                      onPressed: onOpen,
                      child: Text(zh ? '调整排序偏好' : 'Adjust ranking preference')),
              ]),
      ],
    ));
  }
}

class _GrantPresetBar extends StatelessWidget {
  const _GrantPresetBar({
    super.key,
    required this.selected,
    required this.focusNodes,
    required this.enabled,
    required this.hasScope,
    required this.hasOriginalGroup,
    required this.fastestAvailable,
    required this.directOrigin,
    required this.directMatch,
    required this.backup,
    required this.memberCount,
    required this.allowsRace,
    required this.onSelect,
  });

  final _GrantPreset? selected;
  final Map<_GrantPreset, FocusNode> focusNodes;
  final bool enabled,
      hasScope,
      hasOriginalGroup,
      directOrigin,
      directMatch,
      allowsRace;
  final bool fastestAvailable;
  final String? backup;
  final int? memberCount;
  final void Function(_GrantPreset, {bool preview}) onSelect;

  @override
  Widget build(BuildContext context) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final theme = Theme.of(context);
    final comparison = directOrigin
        ? backup == null
            ? fastestAvailable && directMatch
                ? s('先选备用组，再比较直连和组内可用节点。',
                    'Choose a backup group to compare its eligible nodes with DIRECT.')
                : s('当前没有可用的代理组与直连（DIRECT）比较。',
                    'No eligible proxy group is available to compare with DIRECT.')
            : directMatch
                ? s('比较直连和「$backup」中所有可用节点（共 $memberCount 个成员）。',
                    'Compare DIRECT with all eligible nodes in $backup ($memberCount ${memberCount == 1 ? "member" : "members"}).')
                : s('比较直连（DIRECT）与「$backup」的当前节点。',
                    'Compare DIRECT with the current node in $backup.')
        : s('自动比较直连（DIRECT）与授权节点。', 'Compare DIRECT with authorized nodes.');
    final race = allowsRace
        ? s('允许 TLS 竞速，符合条件的 MATCH 连接也可并行建连。',
            'Allow TLS racing and, for eligible MATCH connections, parallel TCP setup.')
        : '';
    final options = [
      (
        _GrantPreset.safe,
        const Key('grant-preset-safe'),
        Icons.shield_outlined,
        s('仅组内优选', 'Original group only'),
        hasScope && !hasOriginalGroup
            ? s('此范围使用固定出口，没有原策略组可供优选。',
                'This scope has a fixed exit and no original proxy group.')
            : s('仅在原策略组内择优，不跨直连与代理边界。',
                'Rank only within the original proxy group. Keep DIRECT and proxy separate.'),
      ),
      (
        _GrantPreset.fastest,
        const Key('grant-preset-boost'),
        Icons.bolt_rounded,
        fastestAvailable
            ? s('跨界竞速（推荐）', 'Cross-boundary + race (Recommended)')
            : s('跨界竞速', 'Cross-boundary + race'),
        [comparison, if (race.isNotEmpty) race].join(s('', ' ')),
      ),
      (
        _GrantPreset.custom,
        const Key('grant-preset-custom'),
        Icons.tune_rounded,
        s('自定义边界', 'Custom boundaries'),
        s('分别设置跨组、后台比较和并发尝试。',
            'Set group switching, background checks and parallel attempts separately.'),
      ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child:
              Text(_grantGuarantee(context), style: theme.textTheme.bodySmall),
        ),
        LayoutBuilder(builder: (context, constraints) {
          final wide = constraints.maxWidth >=
              660 * MediaQuery.textScalerOf(context).scale(1);
          final cards = options.map((option) {
            final (preset, key, icon, title, body) = option;
            final custom = preset == _GrantPreset.custom;
            final available = switch (preset) {
              _GrantPreset.safe => hasScope && hasOriginalGroup,
              _GrantPreset.fastest => hasScope && fastestAvailable,
              _GrantPreset.custom => true,
            };
            final active = selected == preset && available;
            final canSelect = enabled && available;
            final selection = Semantics(
              key: key,
              identifier: 'netpilot.permissions.preset.${preset.name}',
              button: true,
              enabled: canSelect,
              selected: active,
              child: InkWell(
                focusNode: focusNodes[preset],
                onTap: canSelect ? () => onSelect(preset) : null,
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        ExperienceIconTile(
                            available ? icon : Icons.lock_outline_rounded,
                            size: 32,
                            tone: available
                                ? ExperienceTone.action
                                : ExperienceTone.neutral),
                        const SizedBox(width: 8),
                        Expanded(
                            child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                              Text(title,
                                  style: theme.textTheme.titleSmall?.copyWith(
                                    color: active
                                        ? theme.colorScheme.primary
                                        : null,
                                    fontSize: 15,
                                    height: 1.4,
                                    fontWeight: FontWeight.w700,
                                  )),
                              const SizedBox(height: 2),
                              Text(body,
                                  style: theme.textTheme.bodySmall?.copyWith(
                                    color: theme.colorScheme.onSurfaceVariant,
                                    height: 1.5,
                                  )),
                            ])),
                      ]),
                ),
              ),
            );
            return Material(
              color: active
                  ? theme.colorScheme.primaryContainer
                  : theme.colorScheme.surfaceContainerLowest,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(18),
                side: active
                    ? BorderSide(color: theme.colorScheme.primary, width: 1.5)
                    : BorderSide.none,
              ),
              clipBehavior: Clip.antiAlias,
              child: Column(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (wide) Expanded(child: selection) else selection,
                    if (!custom && available)
                      TextButton(
                        style: TextButton.styleFrom(
                            alignment: AlignmentDirectional.centerEnd),
                        key: Key('grant-quick-preview-${preset.name}'),
                        onPressed: canSelect
                            ? () => onSelect(preset, preview: true)
                            : null,
                        child: Text(s('预览此方案', 'Preview this preset'),
                            semanticsLabel: s('预览$title', 'Preview $title')),
                      ),
                  ]),
            );
          }).toList();
          if (wide) {
            return IntrinsicHeight(
                child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final (index, card) in cards.indexed) ...[
                  if (index > 0) const SizedBox(width: 8),
                  Expanded(child: card),
                ],
              ],
            ));
          }
          return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final (index, card) in cards.indexed) ...[
                  if (index > 0) const SizedBox(height: 6),
                  card,
                ],
              ]);
        }),
      ],
    );
  }
}

String _grantGuarantee(BuildContext context) => context.t.isZh
    ? '授权仅作用于后续新连接，不修改原 YAML，随时可撤销。'
    : 'Permission applies only to future new connections. Your original YAML stays unchanged. You can revoke permission at any time.';

class _GrantBackgroundNotice extends StatelessWidget {
  const _GrantBackgroundNotice();

  @override
  Widget build(BuildContext context) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    Widget note(IconData icon, String description) => Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Icon(icon, size: 16, color: colors.primary)),
            const SizedBox(width: 8),
            Expanded(
                child: Text(description,
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: colors.onSurfaceVariant))),
          ],
        );
    return Column(
      key: const Key('grant-reviewed-background'),
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        const Divider(height: 1),
        Text(s('仅限 MATCH · 目标可见直连 IP', 'MATCH only · Sites see your direct IP'),
            style: theme.textTheme.titleSmall?.copyWith(color: colors.primary)),
        note(
            Icons.visibility_outlined,
            s('后台比较时，代理可见目标。不发送页面请求。',
                'Background checks reveal the destination to the proxy. No page request is sent.')),
        note(
            Icons.dns_outlined,
            s('使用 Fake-IP 时，会向直连加密 DNS 查询该域名。',
                'With Fake-IP, your configured direct DNS over HTTPS service receives the domain name.')),
        note(
            Icons.tune_rounded,
            s('仅「智能均衡」和「低延迟」会比较多次响应慢的目标。',
                'Only Smart balance and Low latency compare destinations with repeated delays.')),
        note(
            Icons.wifi_rounded,
            s('仅限非计费 Wi-Fi 或有线网络。关屏或省电时暂停。',
                'Unmetered Wi-Fi or Ethernet only. Paused in power saver or when the screen is off.')),
        note(
            Icons.timer_outlined,
            s('每小时最多 12 组。两条线路各尝试一次 TLS 握手，会消耗流量和电量。',
                'Up to 12 pairs per hour. One TLS handshake per path uses extra data and battery.')),
      ],
    );
  }
}

class _GrantReviewSummary extends StatelessWidget {
  const _GrantReviewSummary({required this.review, required this.ranking});
  final pb.EnhancementGrantReview review;
  final Widget ranking;

  @override
  Widget build(BuildContext context) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final scope = review.scope;
    final permissions = review.permissions;
    final rule = scope.hasTarget() ? scope.target.rule : scope.rule;
    final match =
        '${targetMatchedRuleTitle(context, rule.kind, rule.value)} → ${rule.originalAdapter}';
    final location = '${rule.ruleSpace} · #${rule.bindingOrdinal}';
    final scopeLabel = scope.hasGroup()
        ? s('策略组 · ${scope.group.name}', 'Proxy group · ${scope.group.name}')
        : scope.hasTarget()
            ? '${s('目标', 'Target')} · ${_grantEndpoint(context, scope.target.value, scope.target.port, scope.target.protocol, scope.target.family)}\n$match ($location)'
            : '${s('规则', 'Rule')} · $match ($location)';
    final count = review.originalGroup.effectiveMemberCount;
    final otherCount = permissions.otherGroups.length;
    // A reviewed backup binds a member set without reporting its count.
    // Never present the two roots as an exact count of available paths.
    final matchBackup = reviewedMatchBackup(scope, permissions);
    final groupNames = permissions.otherGroups.map((g) => g.name);
    final hasOriginalGroup = review.originalGroup.name.isNotEmpty;
    final exits = [
      if (!hasOriginalGroup) rule.originalAdapter,
      if (permissions.proxyToDirect && rule.originalAdapter != 'DIRECT')
        'DIRECT',
      ...groupNames,
    ];
    final String candidates;
    if (matchBackup != null) {
      candidates = s('直连与「$matchBackup」的所有可用节点',
          'DIRECT and all eligible nodes in $matchBackup');
    } else if (!hasOriginalGroup) {
      candidates = s('审阅的候选出口 · ${exits.length}（${exits.join('、')}）',
          'Reviewed candidate exits · ${exits.length} (${exits.join(', ')})');
    } else if (permissions.withinOriginalGroup) {
      candidates = s('原组候选 · ${review.originalGroup.name}（$count 个成员）',
          'Original group candidates · ${review.originalGroup.name} ($count ${count == 1 ? 'member' : 'members'})');
    } else {
      candidates = s('原组仅使用当前出口 · ${review.originalGroup.name}（1 个候选）',
          'Current group exit only · ${review.originalGroup.name} (1 candidate)');
    }
    final cross = permissions.directToProxy || permissions.proxyToDirect;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final scopeTitle = Text(scopeLabel,
        key: const Key('grant-reviewed-scope'),
        style: theme.textTheme.titleMedium);
    final summary = RoutingPanel(
      key: const Key('grant-scope-card'),
      highlighted: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 10,
        children: [
          Row(children: [
            const ExperienceIconTile(Icons.shield_outlined,
                size: 36, tone: ExperienceTone.action),
            const SizedBox(width: 10),
            Expanded(
                child: Semantics(
                    header: true,
                    child: permissions.backgroundHandshake
                        ? scopeTitle
                        : Text(s('确认授权范围', 'Review scope'),
                            style: theme.textTheme.titleLarge))),
          ]),
          if (permissions.backgroundHandshake)
            const _GrantBackgroundNotice()
          else
            scopeTitle,
          Text(_grantGuarantee(context),
              key: const Key('grant-reviewed-guarantee'),
              style: theme.textTheme.bodyMedium
                  ?.copyWith(color: colors.onSurfaceVariant)),
          const Divider(height: 1),
          Text(candidates,
              key: const Key('grant-reviewed-candidates'),
              style: theme.textTheme.titleSmall),
          if (matchBackup != null)
            Text(s('按目标逐步比较，保留组内默认选择。',
                'Compare paths for each destination over time. The group default stays unchanged.')),
          if (hasOriginalGroup && exits.isNotEmpty)
            Text(s('另有 ${exits.length} 个候选出口 · ${exits.join('、')}',
                'Additional candidate exits · ${exits.length} (${exits.join(', ')})')),
          if (permissions.directToProxy && !hasOriginalGroup && otherCount == 0)
            Text(s('本次范围没有用于比较的代理组。',
                'This scope includes no proxy group to compare.')),
          if (scope.hasTarget()) ...[
            Text(s('仅限此目标命中上述原规则时生效，其他端口、协议、地址族或命中其他规则的连接均不包含。',
                'Only this exact target and original rule match are included. Other ports, protocols, address families and rule matches are excluded.')),
            Text(s('此目标授权优先，规则和组权限不合并。授权无效、过期或执行未确认时沿用原配置，不借用更宽权限换路。',
                'For this target, rule and group permissions are not combined. If target permission is invalid, expired or unconfirmed, the original route applies without borrowing broader permissions.'))
          ],
        ],
      ),
    );
    String allowed(bool yes) =>
        yes ? s('允许', 'Allowed') : s('不允许', 'Not allowed');
    Widget permission(String label, bool yes, {String? detail}) =>
        Row(children: [
          Icon(yes ? Icons.check_circle_outline : Icons.lock_outline_rounded,
              size: 17, color: yes ? colors.primary : colors.onSurfaceVariant),
          const SizedBox(width: 8),
          Expanded(
              child: Text('$label · ${detail ?? allowed(yes)}',
                  style: theme.textTheme.bodyMedium)),
        ]);
    final details = RoutingPanel(
      key: const Key('grant-permissions-card'),
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 10,
          children: [
            Semantics(
                header: true,
                child: Text(s('许可明细', 'Permissions'),
                    style: theme.textTheme.titleLarge)),
            permission(s('原组内', 'Within original group'),
                permissions.withinOriginalGroup),
            permission(s('其他组', 'Other groups'), otherCount > 0,
                detail:
                    otherCount == 0 ? s('无', 'None') : groupNames.join(', ')),
            permission(
                s('代理 → 直连', 'Proxy → DIRECT'), permissions.proxyToDirect),
            permission(
                s('直连 → 代理', 'DIRECT → proxy'), permissions.directToProxy),
            permission(s('后台比较线路', 'Background comparison'),
                permissions.backgroundHandshake),
            const Divider(height: 1),
            Text(
                cross
                    ? s('确认后可比较直连（DIRECT）与授权节点。',
                        'Confirming allows DIRECT and authorized nodes to be compared.')
                    : s('保留直连与代理的边界，禁止跨边界比较。',
                        'DIRECT and proxy stay separate. Cross-boundary comparison is off.'),
                key: const Key('grant-reviewed-crossing'),
                style: theme.textTheme.titleSmall?.copyWith(
                    color: cross ? colors.primary : colors.onSurface)),
            Text(
                permissions.hedge
                    ? s('最多两条授权线路可竞速 TLS 握手。命中 MATCH 的普通 TCP 连接在符合条件时可并行建连。备选代理可见目标，应用请求只发一次。',
                        'TLS handshakes may race on up to two authorized paths. Eligible MATCH connections can also try parallel TCP setup. The backup proxy can see the destination. Only the winner carries application data.')
                    : s('并行建连和 TLS 竞速关闭。',
                        'Parallel TCP setup and TLS racing are off.'),
                key: const Key('grant-reviewed-hedge')),
            ranking,
          ]),
    );
    return RoutingColumns(primary: summary, secondary: details);
  }
}
