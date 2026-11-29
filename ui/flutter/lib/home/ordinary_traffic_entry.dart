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
  final ValueChanged<TargetIdentityView>? onInspectTarget;
  final ClearTargetMemory? onClearTargetMemory;
  @override
  State<OrdinaryTrafficEntry> createState() => _OrdinaryTrafficEntryState();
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
    final v = (ModalRoute.isCurrentOf(context) ?? true) || _inspectingWins;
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
      final crossover = active?.any((record) =>
          record.permissions.directToProxy || record.permissions.proxyToDirect);
      String flag(bool? enabled) => enabled == null
          ? '—'
          : enabled
              ? t('已授权', 'Allowed')
              : t('关闭', 'Off');
      final entries = [
        (
          Icons.tune_rounded,
          t('组内候选优选', 'Within-group ranking'),
          within == null
              ? '—'
              : t('$within 条授权',
                  within == 1 ? '1 permission' : '$within permissions'),
          t('仅调整授权内的新连接', 'New connections in approved scope'),
          (within ?? 0) > 0
        ),
        (
          Icons.hub_outlined,
          t('跨策略组选路', 'Other groups'),
          flag(across),
          t('逐条规则单独授权', 'Each rule needs its own approval'),
          across == true
        ),
        (
          Icons.shield_outlined,
          t('直连与代理隔离', 'Direct and proxy boundary'),
          flag(crossover),
          t('跨边界单独授权', 'Crossing needs separate approval'),
          crossover == true
        ),
      ];
      final theme = Theme.of(context);
      Widget card((IconData, String, String, String, bool) entry) {
        final enabled = entry.$5 && !widget.paused;
        final status =
            widget.paused && entry.$3 != '—' ? t('已暂停', 'Paused') : entry.$3;
        final contents = Padding(
          padding: const EdgeInsets.all(9),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            SizedBox(
              width: double.infinity,
              child: Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 6,
                runSpacing: 4,
                children: [
                  Row(mainAxisSize: MainAxisSize.min, children: [
                    Icon(entry.$1,
                        size: 14,
                        color: enabled
                            ? const Color(0xff046c4e)
                            : const Color(0xff64748b)),
                    const SizedBox(width: 5),
                    Flexible(
                      child: Text(entry.$2,
                          style: theme.textTheme.labelLarge?.copyWith(
                              fontSize: 12, fontWeight: FontWeight.w700)),
                    ),
                  ]),
                  Tooltip(
                    message: entry.$3,
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: enabled
                            ? const Color(0xffecfdf5)
                            : const Color(0xfff1f5f9),
                        borderRadius: BorderRadius.circular(5),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 5, vertical: 2),
                        child: Text(status,
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontSize: 10,
                              fontWeight: FontWeight.w700,
                              color: enabled
                                  ? const Color(0xff046c4e)
                                  : const Color(0xff475569),
                            )),
                      ),
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 5),
            Text(entry.$4,
                style: theme.textTheme.labelSmall
                    ?.copyWith(fontSize: 10.5, color: const Color(0xff64748b))),
          ]),
        );
        return Semantics(
          button: true,
          child: AnimatedContainer(
            duration: ExperienceMotion.transition(context),
            curve: ExperienceMotion.curve,
            decoration: BoxDecoration(
              color:
                  enabled ? const Color(0xfff5fcf9) : const Color(0xfff8fafc),
              borderRadius: BorderRadius.circular(9),
              border: Border.all(
                  color: enabled
                      ? const Color(0xffa7f3d0)
                      : const Color(0xffe2e7f0)),
            ),
            child: Material(
              type: MaterialType.transparency,
              child: InkWell(
                borderRadius: BorderRadius.circular(9),
                onTap: widget.onOpen,
                child: contents,
              ),
            ),
          ),
        );
      }

      return ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(8),
          child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceSectionHeading(
                  t('安全边界', 'Routing authorization'),
                  compact: true,
                  trailing: TextButton(
                    onPressed: widget.onOpen,
                    style: TextButton.styleFrom(
                      visualDensity: VisualDensity.standard,
                      tapTargetSize: MaterialTapTargetSize.padded,
                      foregroundColor: const Color(0xff1456f0),
                      minimumSize: const Size(48, 28),
                      padding: const EdgeInsets.symmetric(
                          horizontal: 6, vertical: 2),
                      textStyle: theme.textTheme.labelSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    child: Text(t('审阅', 'Review')),
                  ),
                ),
                const SizedBox(height: 2),
                LayoutBuilder(builder: (context, box) {
                  final three = box.maxWidth >= 400 &&
                      MediaQuery.textScalerOf(context).scale(1) <= 1.3;
                  if (three) {
                    return IntrinsicHeight(
                      child: Row(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            for (final (i, entry) in entries.indexed) ...[
                              if (i > 0) const SizedBox(width: 6),
                              Expanded(child: card(entry)),
                            ],
                          ]),
                    );
                  }
                  return Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final (i, entry) in entries.indexed) ...[
                          if (i > 0) const SizedBox(height: 6),
                          card(entry),
                        ],
                      ]);
                }),
              ]),
        ),
      );
    }
    final enabled = d?.slots
            .where((s) => currentOrdinaryPermission(
                s, d, DateTime.now().millisecondsSinceEpoch))
            .length ??
        0;
    final ruleCount = enabled == 1 ? '1 rule' : '$enabled rules';
    final waiting = d?.slots.any((s) =>
            s.record.scope.hasRule() &&
            (s.desiredState == 'needs_review' ||
                s.desiredState == 'imported_pending_review')) ??
        false;
    final a = adoption;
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

    final summary = waiting
        ? t('有换线规则需要重新确认', 'Some rerouting rules need your review')
        : widget.paused
            ? t('自动换线已暂停', 'Automatic rerouting is paused')
            : enabled > 0 && !widget.connected
                ? t('已保存 $enabled 条规则的换线许可',
                    'Saved rerouting permission for $ruleCount')
                : enabled > 0 &&
                        a != null &&
                        a.until > DateTime.now().millisecondsSinceEpoch
                    ? t('${a.target} 已改走${a.direction == "direct" ? "直连" : "备用代理"} · ${observationTime(a.at)}',
                        '${a.target} switched to ${a.direction == "direct" ? "direct access" : "the backup proxy"} · ${observationTime(a.at)}')
                    : scopeReadFailed
                        ? t('换线授权或记录暂不可读',
                            'Rerouting permissions or records are unavailable')
                        : enabled > 0
                            ? t('已允许 $enabled 条规则换线，暂无换线记录',
                                '$ruleCount allowed to reroute · No switches recorded yet')
                            : d == null
                                ? t('查看换线规则', 'View rerouting rules')
                                : widget.connected
                                    ? t('可选择哪些规则允许自动换线',
                                        'Choose which rules may reroute')
                                    : t('连接后可选择允许换线的规则',
                                        'Connect to choose which rules may reroute');
    final badgeLabel = waiting
        ? t('待确认', 'Review')
        : widget.paused
            ? t('已暂停', 'Paused')
            : enabled > 0
                ? t('$enabled 条规则已获换线授权', 'Rerouting allowed for $ruleCount')
                : null;
    final badgeTone = waiting
        ? ExperienceTone.caution
        : widget.paused
            ? ExperienceTone.neutral
            : ExperienceTone.action;
    final entry = Semantics(
        identifier: 'netpilot.home.daily_routing',
        container: true,
        child: ListTile(
            key: const Key('home-ordinary-routing'),
            leading: const ExperienceIconTile(Icons.alt_route_rounded,
                tone: ExperienceTone.action, size: 32),
            title: Text(context.t.automaticRerouting),
            subtitle: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(summary),
                if (badgeLabel != null)
                  ExperienceStatusPill(
                      label: badgeLabel, tone: badgeTone, maxLines: 3),
              ],
            ),
            trailing: const Icon(Icons.chevron_right_rounded, size: 19),
            onTap: widget.onOpen));
    final now = DateTime.now().millisecondsSinceEpoch;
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
    if (observations.isEmpty) return entry;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      entry,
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
