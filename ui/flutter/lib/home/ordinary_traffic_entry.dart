import 'dart:async';
import 'dart:math' as math;
import 'package:flutter/material.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../design/experience_components.dart';
import '../rules/ordinary_traffic_scope.dart';
import '../rules/routing_grant_status.dart';
import '../bridge/target_evidence_models.dart';
import 'fastest_route_insights_card.dart';

/// A comparison predicts a path. Only a later returned connection on the
/// same permission, owner and candidate can support a statement about use.
({String target, String direction, int at, int until})? latestDailyAdoption(
    EnhancementTargetCachePage page, pb.ReadEnhancementGrantsResponse desired,
    {required String owner,
    required String artifact,
    required int now,
    String? network}) {
  if (page.facts.profileId != desired.profileId ||
      page.facts.sourceStateVersion.lineage !=
          desired.sourceStateVersion.lineage ||
      now < page.readUnixMs) {
    return null;
  }
  final granted = {
    for (final s in desired.slots)
      if (currentOrdinaryPermission(s, desired, now)) s.record.identitySha256: s
  };
  ({String target, String direction, int at, int until})? latest;
  for (final e in page.facts.entries) {
    final src = e.source, t = e.transfer, slot = granted[src.recordSha256];
    if (slot == null ||
        src.scopeSha256 != slot.scopeSha256 ||
        src.configurationRevision != desired.configurationRevision ||
        src.publication.ownerEpoch != owner ||
        src.publication.artifactSha256 != artifact ||
        network != null && src.networkContextId != network ||
        !e.hasTransfer() ||
        t.state != 'comparison_ready' ||
        t.comparisonIdentitySha256.isEmpty ||
        !t.current.sourceCurrent ||
        !t.current.permissionCurrent ||
        !t.current.receiptCustodyCurrent ||
        t.validUntilUnixMs.toInt() <= now) {
      continue;
    }
    for (final a in t.adoptions) {
      final s = a.selection, at = a.observedAtUnixMs.toInt();
      if (at > page.readUnixMs ||
          at < t.createdAtUnixMs.toInt() ||
          latest != null && at <= latest.at ||
          !{
            'adapter_return',
            'transport_opened',
            'transport_progress',
            'transport_closed'
          }.contains(a.stage) ||
          s.actualAttemptLane != 'rank_selected' ||
          s.comparisonIdentitySha256 != t.comparisonIdentitySha256 ||
          s.selectedCandidateIdentity != a.candidateIdentity) {
        continue;
      }
      final path = t.paths
          .where((p) => p.candidateIdentity == a.candidateIdentity)
          .singleOrNull;
      if (path == null ||
          (path.direction == 'direct') == (src.originalAdapter == 'DIRECT')) {
        continue;
      }
      latest = (
        target: e.target.value,
        direction: path.direction,
        at: at,
        until: t.validUntilUnixMs.toInt()
      );
    }
  }
  return latest;
}

class OrdinaryTrafficEntry extends StatefulWidget {
  const OrdinaryTrafficEntry(
      {super.key,
      required this.client,
      required this.profileId,
      required this.configurationRevision,
      required this.connected,
      required this.onOpen,
      this.onOpenSaved,
      this.cache,
      this.owner = '',
      this.artifact = '',
      this.network,
      this.paused = false,
      this.onInspectTarget,
      this.onClearTargetMemory,
      this.safetyFences = false});
  final EnhancementGrantClientPort client;
  final EnhancementTargetCacheClientPort? cache;
  final String profileId, configurationRevision, owner, artifact;
  final String? network;
  final bool connected, paused;
  final bool safetyFences;
  final Future<void> Function() onOpen;
  final Future<void> Function()? onOpenSaved;
  final ValueChanged<TargetIdentityView>? onInspectTarget;
  final ClearTargetMemory? onClearTargetMemory;

  /// Only the two actions share a row. The asynchronously read observations
  /// below them need the width of the entire workspace.
  Widget withHomeShortcut(Widget shortcut, {required bool sideBySide}) =>
      _HomeShortcuts(shortcut: shortcut, sideBySide: sideBySide, child: this);

  @override
  State<OrdinaryTrafficEntry> createState() => _OrdinaryTrafficEntryState();
}

class _HomeShortcuts extends InheritedWidget {
  const _HomeShortcuts({
    required this.shortcut,
    required this.sideBySide,
    required super.child,
  });

  final Widget shortcut;
  final bool sideBySide;

  @override
  bool updateShouldNotify(_HomeShortcuts oldWidget) =>
      sideBySide != oldWidget.sideBySide || shortcut != oldWidget.shortcut;

  Widget actions(Widget entry) => ExperienceSection(
        child: sideBySide
            ? Row(children: [
                Expanded(child: shortcut),
                const SizedBox(height: 48, child: VerticalDivider(width: 1)),
                Expanded(child: entry),
              ])
            : Column(mainAxisSize: MainAxisSize.min, children: [
                shortcut,
                const Divider(height: 1, indent: 16, endIndent: 16),
                entry,
              ]),
      );
}

class _OrdinaryTrafficEntryState extends State<OrdinaryTrafficEntry> {
  int readId = 0;
  bool visible = false, loading = false;
  bool _inspectingWins = false;
  bool scopeReadFailed = false;
  Timer? refresh;
  pb.ReadEnhancementGrantsResponse? desired;
  pb.ReadEnhancementGrantsResponse? _historyGrants;
  ({String target, String direction, int at, int until})? adoption;
  List<VerifiedRouteInsight> insights = const [];
  final _peaksByGrant = <String, int>{};
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final v = _inspectingWins ||
        (TickerMode.valuesOf(context).enabled &&
            (ModalRoute.isCurrentOf(context) ?? true));
    if (v != visible) {
      visible = v;
      _restart(keepHistory: true);
    }
  }

  @override
  void didUpdateWidget(OrdinaryTrafficEntry old) {
    super.didUpdateWidget(old);
    if ((
          old.client,
          old.cache,
          old.profileId,
          old.configurationRevision,
          old.owner,
          old.artifact,
          old.network,
          old.connected,
          old.paused,
          old.safetyFences,
          old.onInspectTarget != null,
        ) !=
        (
          widget.client,
          widget.cache,
          widget.profileId,
          widget.configurationRevision,
          widget.owner,
          widget.artifact,
          widget.network,
          widget.connected,
          widget.paused,
          widget.safetyFences,
          widget.onInspectTarget != null,
        )) {
      _restart();
    }
  }

  void _restart({bool keepHistory = false}) {
    readId++;
    loading = false;
    scopeReadFailed = false;
    desired = null;
    adoption = null;
    if (!keepHistory) _forgetWins();
    refresh?.cancel();
    if (visible && !widget.safetyFences) unawaited(_read());
  }

  void _forgetWins() {
    _historyGrants = null;
    insights = const [];
    _peaksByGrant.clear();
  }

  Future<void> _read() async {
    if (loading || !mounted || !visible) return;
    final id = readId;
    loading = true;
    try {
      final d = await widget.client.read(widget.profileId);
      if (!mounted || id != readId) return;
      if (d.profileId != widget.profileId ||
          d.configurationRevision != widget.configurationRevision) {
        setState(() {
          desired = null;
          adoption = null;
          _forgetWins();
          scopeReadFailed = true;
        });
        return;
      }
      final now = DateTime.now().millisecondsSinceEpoch;
      setState(() {
        final previous = _historyGrants;
        if (previous != d) {
          final oldSlots = previous != null &&
                  previous.sourceStateVersion.lineage ==
                      d.sourceStateVersion.lineage
              ? previous.slots.toSet()
              : const <pb.EnhancementGrantSlot>{};
          final retained = {
            for (final slot in d.slots)
              if (oldSlots.contains(slot) &&
                  currentFastestRoutePermission(slot, d, now))
                slot.record.identitySha256,
          };
          _peaksByGrant.removeWhere((grant, _) => !retained.contains(grant));
          insights =
              insights.where((win) => retained.contains(win.grant)).toList();
          adoption = null;
        }
        _historyGrants = d;
        desired = d;
        scopeReadFailed = false;
      });
      final cache = widget.cache;
      final readInsights = widget.onInspectTarget != null &&
          d.slots.any((s) => currentFastestRoutePermission(s, d, now));
      if (widget.connected &&
          !widget.paused &&
          widget.owner.isNotEmpty &&
          cache != null &&
          (readInsights ||
              d.slots.any((s) => currentOrdinaryPermission(s, d, now)))) {
        final first = await cache.read(widget.profileId, limit: 8);
        if (!mounted || id != readId) return;
        final pages = [first];
        while (readInsights && pages.last.facts.nextPageToken.isNotEmpty) {
          final previous = pages.last;
          final next = await cache.next(previous);
          if (!mounted || id != readId) return;
          if (!next.continues(previous) || next.offset <= previous.offset) {
            throw const FormatException(
                'Routing insight snapshot changed while reading');
          }
          pages.add(next);
        }
        final now = DateTime.now().millisecondsSinceEpoch;
        setState(() {
          adoption = null;
          for (final page in pages) {
            final observed = latestDailyAdoption(page, d,
                owner: widget.owner,
                artifact: widget.artifact,
                network: widget.network,
                now: now);
            if (observed != null && observed.at > (adoption?.at ?? 0)) {
              adoption = observed;
            }
          }
          if (readInsights &&
              first.readUnixMs <= now &&
              first.facts.profileId == d.profileId &&
              first.facts.sourceStateVersion.lineage ==
                  d.sourceStateVersion.lineage) {
            final batch = fastestRouteInsightsForPages(pages, d,
                owner: widget.owner,
                artifact: widget.artifact,
                network: widget.network,
                now: now);
            for (final peak in batch.peaksByGrant.entries) {
              _peaksByGrant[peak.key] =
                  math.max(peak.value, _peaksByGrant[peak.key] ?? 0);
            }
            // Keep witnessed attempts after their cache entry expires.
            final byAttempt = {
              for (final old in insights) old.observation.identity: old
            };
            for (final next in batch.recent) {
              final old = byAttempt[next.observation.identity];
              if (old == null || next.observation.at >= old.observation.at) {
                byAttempt[next.observation.identity] = next;
              }
            }
            final merged = byAttempt.values.toList()
              ..sort((a, b) =>
                  recentRoutingWinsFirst(a.observation, b.observation));
            insights = merged.take(fastestRouteObservationLimit).toList();
          } else {
            _forgetWins();
          }
        });
      } else {
        setState(() {
          adoption = null;
          _forgetWins();
        });
      }
    } catch (_) {
      if (mounted && id == readId) {
        setState(() {
          adoption = null;
          _forgetWins();
          scopeReadFailed = true;
        });
      }
    } finally {
      if (mounted && id == readId) {
        loading = false;
        refresh?.cancel();
        if (widget.connected && widget.cache != null && visible) {
          refresh = Timer(const Duration(seconds: 20), _read);
        }
      }
    }
  }

  @override
  void dispose() {
    readId++;
    refresh?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (widget.safetyFences && RoutingGrantStatus.maybeOf(context) == null) {
      return RoutingGrantReader(
        client: widget.client,
        profileId: widget.profileId,
        configurationRevision: widget.configurationRevision,
        child: Builder(builder: _buildEntry),
      );
    }
    return _buildEntry(context);
  }

  Widget _buildEntry(BuildContext context) {
    final zh = context.appLanguage == AppLanguage.zh;
    String t(String cn, String en) => zh ? cn : en;
    final d = desired;
    if (widget.safetyFences) {
      final active = RoutingGrantStatus.maybeOf(context)?.active;
      final within = active
          ?.where((record) => record.permissions.withinOriginalGroup)
          .length;
      final across = active?.any(permitsOtherGroups);
      final toProxy = active?.any((record) => record.permissions.directToProxy);
      final toDirect =
          active?.any((record) => record.permissions.proxyToDirect);
      final crossing = toProxy == true || toDirect == true;
      final unknown = t('待确认', 'Unknown');
      final off = t('未授权', 'Not allowed');
      final scope = switch ((toProxy, toDirect)) {
        (true, true) => t('双向', 'Both directions'),
        (true, _) => t('直连 → 代理', 'Direct → proxy'),
        (_, true) => t('代理 → 直连', 'Proxy → direct'),
        (false, false) => off,
        _ => unknown,
      };
      final only = active?.singleOrNull;
      final backup = only == null
          ? null
          : reviewedMatchBackup(only.scope, only.permissions);
      // A direct rule has no original policy group. Saying both “Within
      // a group” and “Other groups” are disabled hides the actual grant.
      final entries = backup != null && backup.isNotEmpty
          ? [
              (
                Icons.swap_horiz_rounded,
                t('允许的方向', 'Allowed direction'),
                scope,
                crossing
              ),
              (Icons.hub_outlined, t('备用策略组', 'Backup group'), backup, true),
              (
                Icons.tune_rounded,
                t('组内选线', 'Within a group'),
                t('比较可用节点', 'Compare eligible nodes'),
                true
              ),
            ]
          : [
              (
                Icons.tune_rounded,
                t('组内选线', 'Within a group'),
                within == null
                    ? unknown
                    : within == 0
                        ? off
                        : t(
                            '$within 条授权',
                            within == 1
                                ? '1 permission'
                                : '$within permissions'),
                (within ?? 0) > 0,
              ),
              (
                Icons.hub_outlined,
                t('跨策略组选路', 'Other groups'),
                across == null
                    ? unknown
                    : across
                        ? t('已授权', 'Allowed')
                        : off,
                across == true,
              ),
              (
                Icons.swap_horiz_rounded,
                t('直连与代理互切', 'Direct / proxy switching'),
                scope,
                crossing
              ),
            ];
      final theme = Theme.of(context);
      final colors = theme.colorScheme;
      Widget permission(
          (IconData, String, String, bool) item, bool horizontal) {
        final enabled = item.$4 && !widget.paused;
        final ink = enabled ? const Color(0xff00765f) : colors.onSurfaceVariant;
        final state = Text(
            widget.paused && item.$4 ? t('已暂停', 'Paused') : item.$3,
            maxLines:
                backup != null && item.$1 == Icons.hub_outlined ? 2 : null,
            overflow: backup != null && item.$1 == Icons.hub_outlined
                ? TextOverflow.ellipsis
                : null,
            style: theme.textTheme.labelLarge
                ?.copyWith(color: ink, fontWeight: FontWeight.w700));
        final title = Text(item.$2,
            style: theme.textTheme.bodyMedium?.copyWith(
                color: colors.onSurface, fontWeight: FontWeight.w600));
        final badge = Container(
          width: 31,
          height: 31,
          decoration: BoxDecoration(
              color: enabled
                  ? const Color(0xffe0f8f0)
                  : colors.surfaceContainerLow,
              borderRadius: BorderRadius.circular(11)),
          child: Icon(item.$1, size: 18, color: enabled ? ink : colors.primary),
        );
        return Row(children: [
          badge,
          const SizedBox(width: 10),
          Expanded(
              child: horizontal
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [title, const SizedBox(height: 3), state])
                  : OverflowBar(
                      alignment: MainAxisAlignment.spaceBetween,
                      spacing: 6,
                      overflowSpacing: 4,
                      children: [title, state])),
        ]);
      }

      // The three values describe one action. One focus stop lets TalkBack
      // read the scope before opening the same review as a pointer tap.
      return ExperienceSection(
        radius: 21,
        child: Semantics(
          button: true,
          child: InkWell(
            key: const Key('routing-permissions-overview'),
            onTap: widget.onOpen,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(17, 15, 17, 16),
              child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    OverflowBar(
                        alignment: MainAxisAlignment.spaceBetween,
                        children: [
                          Text(t('安全边界', 'Routing authorization'),
                              style: theme.textTheme.titleMedium),
                          Row(mainAxisSize: MainAxisSize.min, children: [
                            Flexible(
                                child: Text(t('管理授权', 'Manage permissions'),
                                    style: theme.textTheme.labelLarge
                                        ?.copyWith(color: colors.primary))),
                            Icon(Icons.chevron_right_rounded,
                                color: colors.primary, size: 18),
                          ]),
                        ]),
                    const SizedBox(height: 12),
                    LayoutBuilder(builder: (context, box) {
                      final horizontal = box.maxWidth >= 570 &&
                          MediaQuery.textScalerOf(context).scale(1) <= 1.15;
                      if (horizontal) {
                        return Row(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              for (final (i, item) in entries.indexed) ...[
                                if (i > 0) const SizedBox(width: 12),
                                Expanded(child: permission(item, true)),
                              ],
                            ]);
                      }
                      return Column(children: [
                        for (final (i, item) in entries.indexed) ...[
                          if (i > 0) const SizedBox(height: 10),
                          permission(item, false),
                        ],
                      ]);
                    }),
                  ]),
            ),
          ),
        ),
      );
    }
    final now = DateTime.now().millisecondsSinceEpoch;
    // The daily rule picker only edits a subset of saved scopes. If it
    // would hide a permission, open the full saved list instead.
    var ordinary = 0, rules = 0, groups = 0, targets = 0;
    var waiting = false;
    if (d != null && d.configurationRevision.isNotEmpty) {
      for (final slot in d.slots) {
        if (slot.profileId != d.profileId) continue;
        if (slot.desiredState == 'needs_review' ||
            slot.desiredState == 'imported_pending_review') {
          waiting = true;
          continue;
        }
        if (!currentFastestRoutePermission(slot, d, now)) continue;
        final scope = slot.record.scope;
        if (scope.hasGroup()) {
          groups++;
        } else if (scope.hasTarget()) {
          targets++;
        } else if (scope.hasRule()) {
          rules++;
          if (ordinaryPermissionShape(slot)) ordinary++;
        }
      }
    }
    final needsSaved = waiting || groups > 0 || targets > 0 || rules > ordinary;
    final counts = [
      if (rules > 0) t('$rules 条规则', rules == 1 ? '1 rule' : '$rules rules'),
      if (groups > 0)
        t('$groups 个策略组', groups == 1 ? '1 group' : '$groups groups'),
      if (targets > 0)
        t('$targets 个目标', targets == 1 ? '1 target' : '$targets targets'),
    ].join(zh ? '、' : ', ');
    final approved = t('已授权 $counts', '$counts approved');
    final a = ordinary > 0 && (adoption?.until ?? 0) > now ? adoption : null;
    String observationTime(int timestamp) {
      final observed = DateTime.fromMillisecondsSinceEpoch(timestamp);
      final localization = MaterialLocalizations.of(context);
      final time = localization.formatTimeOfDay(
          TimeOfDay.fromDateTime(observed),
          alwaysUse24HourFormat:
              zh || MediaQuery.of(context).alwaysUse24HourFormat);
      return DateUtils.isSameDay(observed, DateTime.now())
          ? time
          : '${localization.formatShortDate(observed)} $time';
    }

    // The most recent transfer comparison covers only part of the route
    // history. No such comparison says nothing about TLS or a fallback win.
    final String summary;
    if (widget.paused) {
      summary = t('自动换线已暂停', 'Automatic rerouting is paused');
    } else if (waiting) {
      summary = t('有换线授权需要重新确认', 'Review saved permissions');
    } else if (scopeReadFailed) {
      summary =
          t('换线授权或记录暂不可读', 'Rerouting permissions or records are unavailable');
    } else if (a != null && widget.connected) {
      summary = t(
          '${a.target} 已改走${a.direction == "direct" ? "直连" : "备用代理"} · ${observationTime(a.at)}',
          '${a.target} switched to ${a.direction == "direct" ? "direct access" : "the backup proxy"} · ${observationTime(a.at)}');
    } else if (needsSaved) {
      summary = approved;
    } else if (ordinary > 0) {
      summary = widget.connected
          ? t('$approved · 管理选线范围', '$approved · Manage routing')
          : t('$approved · 连接后查看线路', '$approved · Connect to see routes');
    } else if (d == null) {
      summary = t('查看换线规则', 'View rerouting rules');
    } else {
      summary = widget.connected
          ? t('选择参与智能选线的规则', 'Choose rules for smart routing')
          : t('连接后设置智能选线', 'Connect to set up smart routing');
    }
    final showGrantCount = !widget.paused &&
        !scopeReadFailed &&
        counts.isNotEmpty &&
        (waiting || a != null && widget.connected);
    final type = Theme.of(context).textTheme;
    final shortcuts =
        context.dependOnInheritedWidgetOfExactType<_HomeShortcuts>();
    final action = Semantics(
        identifier: 'netpilot.home.daily_routing',
        container: true,
        child: ListTile(
            key: const Key('home-ordinary-routing'),
            leading: ExperienceIconTile(Icons.alt_route_rounded,
                tone: widget.paused
                    ? ExperienceTone.neutral
                    : waiting
                        ? ExperienceTone.caution
                        : ExperienceTone.action,
                size: 32),
            title: Text(context.t.automaticRerouting, style: type.titleSmall),
            subtitle: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(summary, style: type.bodySmall),
                if (showGrantCount)
                  ExperienceStatusPill(
                      label: approved,
                      tone: ExperienceTone.action,
                      maxLines: 3),
              ],
            ),
            trailing: const Icon(Icons.chevron_right_rounded, size: 19),
            onTap: needsSaved && !widget.paused
                ? widget.onOpenSaved ?? widget.onOpen
                : widget.onOpen));
    final grants = {
      if (d != null)
        for (final slot in d.slots)
          if (currentFastestRoutePermission(slot, d, now))
            slot.record.identitySha256,
    };
    final observations = [
      for (final insight in insights)
        if (grants.contains(insight.grant)) insight.observation,
    ];
    final entry = shortcuts?.actions(action) ?? action;
    if (observations.isEmpty) return entry;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      entry,
      const SizedBox(height: 10),
      FastestRouteInsightsCard(
          observations: observations,
          peakDownloadBps: grants
              .map((grant) => _peaksByGrant[grant] ?? 0)
              .fold<int>(0, math.max),
          onInspectionChanged: (open) => _inspectingWins = open,
          onInspectTarget: widget.onInspectTarget,
          onClearTargetMemory: widget.onClearTargetMemory == null
              ? null
              : (target) async {
                  final cleared = await widget.onClearTargetMemory!(target);
                  if (cleared.confirmed && mounted) setState(_restart);
                  return cleared;
                }),
    ]);
  }
}
