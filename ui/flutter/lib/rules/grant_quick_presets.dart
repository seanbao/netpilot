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

// A reviewed group can exceed the per-flow candidate budget. Native keeps the
// actual original and authorized alternatives within that budget. Its scoped
// group inspection supports up to 64 published members.
bool _dailyFailoverGroup(pb.EnhancementGrantGroupChoice group) =>
    _eligibleGroup(group) &&
    group.effectiveMemberCount >= 2 &&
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
    required this.backup,
    required this.allowsRace,
    required this.onSelect,
  });

  final _GrantPreset? selected;
  final Map<_GrantPreset, FocusNode> focusNodes;
  final bool enabled, hasScope, hasOriginalGroup, directOrigin, allowsRace;
  final bool fastestAvailable;
  final String? backup;
  final void Function(_GrantPreset, {bool preview}) onSelect;

  @override
  Widget build(BuildContext context) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final theme = Theme.of(context);
    final comparison = directOrigin
        ? backup == null
            ? s('当前没有可用的代理组与直连（DIRECT）比较。',
                'No eligible proxy group is available to compare with DIRECT.')
            : s('比较直连（DIRECT）与「$backup」的当前节点。',
                'Compare DIRECT with the current node in $backup.')
        : s('自动比较直连（DIRECT）与授权节点。', 'Compare DIRECT with authorized nodes.');
    final race = allowsRace
        ? s('冷启动 TLS 握手可在最多两条合适的线路上竞速。',
            'A cold-start TLS handshake can race on up to two eligible paths.')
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
        s('逐项选择跨组、主动探测和并发尝试等权限。',
            'Choose individual permissions for other groups, active probes and hedging.'),
      ),
    ];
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
      return ExperienceSection(
        tone: active ? ExperienceTone.action : ExperienceTone.neutral,
        child: Column(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Semantics(
                key: key,
                button: true,
                enabled: canSelect,
                selected: active,
                child: InkWell(
                  focusNode: focusNodes[preset],
                  onTap: canSelect ? () => onSelect(preset) : null,
                  child: Padding(
                    padding: const EdgeInsets.all(10),
                    child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          ExperienceIconTile(
                              available ? icon : Icons.lock_outline_rounded,
                              size: 30,
                              tone: active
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
                                      fontWeight: FontWeight.w700,
                                    )),
                                const SizedBox(height: 2),
                                Text(body,
                                    style: theme.textTheme.bodySmall?.copyWith(
                                      color: theme.colorScheme.onSurfaceVariant,
                                    )),
                              ])),
                        ]),
                  ),
                ),
              ),
              if (!custom && available)
                Align(
                  alignment: AlignmentDirectional.centerEnd,
                  child: TextButton(
                    key: Key('grant-quick-preview-${preset.name}'),
                    onPressed: canSelect
                        ? () => onSelect(preset, preview: true)
                        : null,
                    child: Text(s('预览此方案', 'Preview this preset'),
                        semanticsLabel: s('预览$title', 'Preview $title')),
                  ),
                ),
            ]),
      );
    }).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child:
              Text(_grantGuarantee(context), style: theme.textTheme.bodySmall),
        ),
        LayoutBuilder(builder: (context, constraints) {
          if (constraints.maxWidth >=
              660 * MediaQuery.textScalerOf(context).scale(1)) {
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

class _GrantReviewSummary extends StatelessWidget {
  const _GrantReviewSummary({required this.review});
  final pb.EnhancementGrantReview review;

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
    // Only the original group carries an effective member count. Other
    // reviewed bindings identify group exits without enumerating their nodes.
    final groupNames = permissions.otherGroups.map((g) => g.name);
    final hasOriginalGroup = review.originalGroup.name.isNotEmpty;
    final exits = [
      if (!hasOriginalGroup) rule.originalAdapter,
      if (permissions.proxyToDirect && rule.originalAdapter != 'DIRECT')
        'DIRECT',
      ...groupNames,
    ];
    final String candidates;
    if (!hasOriginalGroup) {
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
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(scopeLabel,
          key: const Key('grant-reviewed-scope'),
          style: Theme.of(context).textTheme.titleMedium),
      Text(candidates, key: const Key('grant-reviewed-candidates')),
      if (hasOriginalGroup && exits.isNotEmpty)
        Text(s('另有 ${exits.length} 个候选出口 · ${exits.join('、')}',
            'Additional candidate exits · ${exits.length} (${exits.join(', ')})')),
      const SizedBox(height: 8),
      Text(
          cross
              ? s('确认后可比较直连（DIRECT）与授权节点。',
                  'Confirming allows DIRECT and authorized nodes to be compared.')
              : s('保留直连与代理的边界，禁止跨边界比较。',
                  'DIRECT and proxy stay separate. Cross-boundary comparison is off.'),
          key: const Key('grant-reviewed-crossing')),
      if (permissions.directToProxy && !hasOriginalGroup && otherCount == 0)
        Text(s('本次范围没有用于比较的代理组。',
            'This scope includes no proxy group to compare.')),
      Text(
          permissions.hedge
              ? s('允许冷启动 TLS 握手在最多两条授权线路上竞速。仅胜出线路传输应用数据。',
                  'A cold-start TLS handshake may race on up to two authorized paths. Only the winner carries application data.')
              : s('冷启动 TLS 握手竞速关闭。', 'Cold-start TLS handshake racing is off.'),
          key: const Key('grant-reviewed-hedge')),
      const SizedBox(height: 8),
      Text(_grantGuarantee(context),
          key: const Key('grant-reviewed-guarantee')),
    ]);
  }
}
