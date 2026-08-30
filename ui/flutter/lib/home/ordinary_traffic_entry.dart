import 'dart:async';
import 'package:flutter/material.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../design/experience_components.dart';
import '../rules/ordinary_traffic_scope.dart';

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
      this.paused = false});
  final EnhancementGrantClientPort client;
  final EnhancementTargetCacheClientPort? cache;
  final String profileId, configurationRevision, owner, artifact;
  final String? network;
  final bool connected, paused;
  final Future<void> Function() onOpen;
  @override
  State<OrdinaryTrafficEntry> createState() => _OrdinaryTrafficEntryState();
}

class _OrdinaryTrafficEntryState extends State<OrdinaryTrafficEntry> {
  int readId = 0;
  bool visible = false, loading = false;
  bool scopeReadFailed = false;
  Timer? refresh;
  pb.ReadEnhancementGrantsResponse? desired;
  ({String target, String direction, int at, int until})? adoption;
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final v = ModalRoute.isCurrentOf(context) ?? true;
    if (v != visible) {
      visible = v;
      _restart();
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
          old.paused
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
          widget.paused
        )) {
      _restart();
    }
  }

  void _restart() {
    readId++;
    loading = false;
    scopeReadFailed = false;
    desired = null;
    adoption = null;
    refresh?.cancel();
    if (visible) unawaited(_read());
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
          scopeReadFailed = true;
        });
        return;
      }
      setState(() {
        desired = d;
        scopeReadFailed = false;
      });
      final cache = widget.cache;
      if (widget.connected &&
          !widget.paused &&
          widget.owner.isNotEmpty &&
          cache != null &&
          d.slots.any((s) => currentOrdinaryPermission(
              s, d, DateTime.now().millisecondsSinceEpoch))) {
        final p = await cache.read(widget.profileId, limit: 16);
        if (!mounted || id != readId) return;
        setState(() => adoption = latestDailyAdoption(p, d,
            owner: widget.owner,
            artifact: widget.artifact,
            network: widget.network,
            now: DateTime.now().millisecondsSinceEpoch));
      } else {
        adoption = null;
      }
    } catch (_) {
      if (mounted && id == readId) {
        setState(() {
          adoption = null;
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
    final zh = context.appLanguage == AppLanguage.zh;
    String t(String cn, String en) => zh ? cn : en;
    final d = desired;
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
    return Semantics(
        identifier: 'netpilot.home.daily_routing',
        container: true,
        child: ListTile(
            key: const Key('home-ordinary-routing'),
            leading: const ExperienceIconTile(Icons.alt_route_rounded,
                tone: ExperienceTone.action),
            title: Text(context.t.automaticRerouting),
            subtitle: Text(summary),
            trailing: const Icon(Icons.chevron_right),
            onTap: widget.onOpen));
  }
}
