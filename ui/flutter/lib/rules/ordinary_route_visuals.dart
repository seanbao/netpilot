part of 'enhancement_grants_page.dart';

/// Scope and timing are shared across the rules, so explain them only once.
class _SelectionIntro extends StatelessWidget {
  const _SelectionIntro({
    required this.title,
    required this.summary,
    this.profile,
    this.notice,
    this.saved = false,
  });

  final String title, summary;
  final String? profile, notice;
  final bool saved;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final ink = saved ? NetPilotTheme.healthy : NetPilotTheme.selectedRoute;
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            theme.colorScheme.primaryContainer,
            if (saved)
              NetPilotTheme.healthySurface
            else
              NetPilotTheme.selectedRouteSurface,
          ],
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(children: [
              DecoratedBox(
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerLowest,
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(9),
                  child: Icon(
                      saved ? Icons.check_rounded : Icons.alt_route_rounded,
                      size: 21,
                      color: ink),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                  child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (profile case final name? when name.isNotEmpty)
                    Text(name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style:
                            theme.textTheme.labelMedium?.copyWith(color: ink)),
                  Semantics(
                    header: true,
                    child: Text(title,
                        style: theme.textTheme.titleMedium?.copyWith(
                            fontWeight: FontWeight.w800,
                            color: NetPilotTheme.graphInk)),
                  ),
                ],
              )),
            ]),
            const SizedBox(height: 9),
            Text(summary,
                style: theme.textTheme.bodySmall
                    ?.copyWith(height: 1.45, color: NetPilotTheme.graphMuted)),
            if (notice case final message?) ...[
              const SizedBox(height: 4),
              _SelectionNotice(message),
            ],
          ],
        ),
      ),
    );
  }
}

/// Each path keeps its own label, including when a long group wraps on a
/// narrow outer screen. Permission to try a path never implies it won.
class _AvailablePaths extends StatelessWidget {
  const _AvailablePaths({required this.original, required this.alternate})
      : directRace = null;
  _AvailablePaths.saved(pb.EnhancementGrantRecord record)
      : original = record.scope.rule.originalAdapter,
        directRace =
            reviewedMatchBackup(record.scope, record.permissions) != null
                ? record.permissions.hedge
                : null,
        alternate = record.permissions.proxyToDirect
            ? 'DIRECT'
            : record.permissions.otherGroups.single.name;
  final String original;
  final String? alternate;
  final bool? directRace;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    Widget path(String label, String name) {
      final direct = name == 'DIRECT';
      final ink = direct ? NetPilotTheme.healthy : NetPilotTheme.brand;
      return DecoratedBox(
        decoration: BoxDecoration(
          color:
              direct ? NetPilotTheme.healthySurface : NetPilotTheme.graphBlue,
          borderRadius: BorderRadius.circular(9),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
          child: Row(mainAxisSize: MainAxisSize.min, children: [
            Icon(direct ? Icons.language_rounded : Icons.dns_outlined,
                size: 15, color: ink),
            const SizedBox(width: 5),
            Flexible(
                child: Text.rich(
                    TextSpan(children: [
                      TextSpan(text: '$label ', style: TextStyle(color: ink)),
                      TextSpan(
                          text: direct ? (zh ? '直连' : 'Direct') : name,
                          style: const TextStyle(fontWeight: FontWeight.w700)),
                    ]),
                    style: theme.textTheme.labelMedium?.copyWith(
                        color: NetPilotTheme.graphInk, height: 1.35))),
          ]),
        ),
      );
    }

    return Wrap(
      spacing: 6,
      runSpacing: 5,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        path(zh ? '原出口' : 'Original', original),
        if (alternate case final name?) path(zh ? '备选' : 'Alternate', name),
        if (directRace != null)
          Text(zh ? '组内所有可用节点' : 'All eligible group nodes',
              style: theme.textTheme.labelMedium
                  ?.copyWith(color: NetPilotTheme.brand)),
        if (directRace case final enabled?)
          Text(
              enabled
                  ? zh
                      ? '已允许并发尝试'
                      : 'Parallel attempts allowed'
                  : zh
                      ? '仅按顺序尝试'
                      : 'Sequential attempts only',
              style: theme.textTheme.labelMedium?.copyWith(
                  color: enabled
                      ? NetPilotTheme.selectedRoute
                      : NetPilotTheme.graphMuted)),
      ],
    );
  }
}

class _DirectRaceSwitch extends StatelessWidget {
  const _DirectRaceSwitch({required this.value, required this.onChanged});
  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    return SwitchListTile(
      key: const Key('ordinary-direct-race'),
      contentPadding: EdgeInsets.zero,
      value: value,
      onChanged: onChanged,
      activeThumbColor: NetPilotTheme.selectedRoute,
      title: Text(zh ? '允许并发尝试' : 'Allow parallel attempts',
          style: theme.textTheme.titleSmall),
      subtitle: Text(
          zh
              ? '符合条件时可竞速 TLS 握手或并行建连。备选代理可见目标，应用请求只发一次。'
              : 'Up to two paths may race TLS handshakes or, where supported, TCP setup. The backup proxy can see the destination. The app request goes over one path.',
          style: theme.textTheme.bodySmall
              ?.copyWith(color: NetPilotTheme.graphMuted, height: 1.4)),
    );
  }
}

class _SavedOrdinaryRule extends StatelessWidget {
  const _SavedOrdinaryRule(this.record);
  final pb.EnhancementGrantRecord record;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    final binding = record.scope.rule;
    final title = switch (dailyRuleKind(binding.kind)) {
      'MATCH' => zh ? '其余流量' : 'Remaining traffic',
      'RULESET' =>
        zh ? '${binding.value} · 整个规则集' : '${binding.value} · Entire rule set',
      'DOMAINSUFFIX' => zh
          ? '${binding.value} · 含子域名'
          : '${binding.value} · Includes subdomains',
      _ => binding.value,
    };
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: ExperienceSection(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        child: Wrap(
          crossAxisAlignment: WrapCrossAlignment.center,
          alignment: WrapAlignment.spaceBetween,
          spacing: 12,
          runSpacing: 8,
          children: [
            Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: theme.textTheme.titleSmall),
                if (record.permissions.withinOriginalGroup)
                  Text(
                      zh
                          ? '组内换线 · 并发尝试'
                          : 'Group switching · Parallel attempts',
                      style: theme.textTheme.bodySmall
                          ?.copyWith(color: NetPilotTheme.selectedRoute)),
              ],
            ),
            _AvailablePaths.saved(record),
          ],
        ),
      ),
    );
  }
}

class _SelectionNotice extends StatelessWidget {
  const _SelectionNotice(this.message,
      {this.icon = Icons.visibility_outlined, this.warning = false});
  final String message;
  final IconData icon;
  final bool warning;
  @override
  Widget build(BuildContext context) {
    final ink = warning ? NetPilotTheme.caution : NetPilotTheme.graphMuted;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Icon(icon, size: 17, color: ink),
        const SizedBox(width: 8),
        Expanded(
            child: Text(message,
                style: Theme.of(context)
                    .textTheme
                    .bodySmall
                    ?.copyWith(height: 1.45, color: ink))),
      ]),
    );
  }
}

extension _DailyRuleView on _DailyRuleSelectionState {
  Widget _choice(pb.EnhancementGrantRuleChoice rule, Set<int> saved,
      Set<int> selected, DailyRuleChanges changes, bool missingHint) {
    final theme = Theme.of(context);
    final n = rule.bindingOrdinal;
    final fallback = n == widget.fallback.bindingOrdinal;
    final checked = selected.contains(n), wasSaved = saved.contains(n);
    final independent = locked(n);
    final unavailable = backupUnavailable(n, saved);
    final direct = rule.originalAdapter == 'DIRECT';
    final matched = host.suggestedRule?.matches(rule) ?? false;
    final alternate = direct
        ? changes.backupGroup ??
            (checked ? null : msg('待选代理组', 'Choose a proxy group'))
        : 'DIRECT';
    final description = fallback
        ? msg('未命中前面规则的连接', 'Connections unmatched by earlier rules')
        : dailyRuleKind(rule.kind) == 'DOMAINSUFFIX'
            ? msg('含子域名', 'Includes subdomains')
            : dailyRuleKind(rule.kind) == 'RULESET'
                ? msg('整个规则集', 'Entire rule set')
                : msg('仅此域名', 'Exact domain');
    final permissions = wasSaved ? slots[n]!.record.permissions : null;
    final failover = permissions?.withinOriginalGroup ??
        widget.catalog.failoverGroup(rule) != null;
    final prior = slots[n];
    final review = prior != null &&
        _renewable(prior) &&
        (prior.record.expiresAtUnixMs == Int64.ZERO ||
            prior.record.expiresAtUnixMs.toInt() > owner._nowMs);
    final label = wasSaved
        ? (checked ? msg('已保存', 'Saved') : msg('将撤销', 'Will revoke'))
        : review
            ? checked
                ? msg('将重新授权', 'Will reauthorize')
                : msg('待重新确认', 'Review needed')
            : matched
                ? msg('本次命中', 'Matched')
                : null;
    final heading = Wrap(
      spacing: 9,
      runSpacing: 2,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        Text(fallback ? msg('其余流量', 'Remaining traffic') : rule.value,
            style: theme.textTheme.titleSmall?.copyWith(
                color: NetPilotTheme.graphInk, fontWeight: FontWeight.w700)),
        Text(description,
            style: theme.textTheme.bodySmall
                ?.copyWith(color: NetPilotTheme.graphMuted)),
        if (label != null)
          Text(label,
              style: theme.textTheme.labelMedium?.copyWith(
                  color: checked
                      ? NetPilotTheme.selectedRoute
                      : NetPilotTheme.caution)),
      ],
    );
    final showPaths = !independent && !unavailable;
    String? note;
    if (independent) {
      note = msg('已有独立授权，在授权详情中管理。',
          'Manage this separate permission in its details.');
    } else if (unavailable) {
      note = msg('没有可用的备用代理组，继续按 YAML 直连。',
          'No eligible backup group. Direct access stays in place.');
    } else if (checked && fallback && direct && !wasSaved) {
      note = msg('按目标逐步比较直连和组内所有可用节点。组内默认选择不变。',
          'Compare direct access with all eligible group nodes over time for each destination. The group default stays unchanged.');
    } else if (checked && failover) {
      note = msg('可竞速 TLS 握手。符合条件的 MATCH 也可并行建连。备选代理可见目标，应用请求只发一次。',
          'Allow TLS racing and parallel TCP setup on eligible MATCH connections. The backup proxy can see the destination. The app request goes over one path.');
    } else if (checked &&
        wasSaved &&
        widget.catalog.failoverGroup(rule) != null) {
      note = msg('当前只允许改走直连。需先取消勾选并保存，再授权组内换线。',
          'Only direct is allowed as an alternative. Uncheck and save before granting group switching.');
    } else if (checked && fallback && !direct && rule.adapterIsGroup) {
      note = msg('新 TCP 连接可用直连取样，也可沿用原代理。',
          'New TCP connections may sample a direct route or keep the proxy.');
    }
    return CheckboxListTile(
      key: ValueKey('daily-rule-$n'),
      contentPadding: const EdgeInsetsDirectional.fromSTEB(2, 7, 12, 7),
      controlAffinity: ListTileControlAffinity.leading,
      value: checked,
      selected: checked,
      activeColor: NetPilotTheme.selectedRoute,
      selectedTileColor:
          NetPilotTheme.selectedRouteSurface.withValues(alpha: .45),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(17)),
      title: Wrap(
        spacing: 12,
        runSpacing: 7,
        alignment: WrapAlignment.spaceBetween,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          heading,
          if (showPaths)
            if (wasSaved)
              _AvailablePaths.saved(slots[n]!.record)
            else
              _AvailablePaths(
                  original: rule.originalAdapter, alternate: alternate),
        ],
      ),
      subtitle: note == null
          ? null
          : Padding(
              padding: const EdgeInsets.only(top: 7),
              child: Text(note,
                  style: theme.textTheme.bodySmall?.copyWith(
                      height: 1.48, color: NetPilotTheme.graphMuted)),
            ),
      onChanged: mutable && !independent && !missingHint && !unavailable
          ? (v) => selectRule(n, v == true)
          : null,
    );
  }
}
