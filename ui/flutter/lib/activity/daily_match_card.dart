import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../design/experience_components.dart';
import '../rules/ordinary_traffic_scope.dart';
import 'target_evidence_presentation.dart';

typedef DailyMatchCatalog = ({
  String ownerEpoch,
  String artifactSha256,
  String? identity,
});

DailyMatchCatalog? dailyMatchCatalog(
    TunnelStatusView? tunnel, ProfileView profile) {
  if (tunnel?.lifecycle.state != TunnelLifecycleStateView.running) return null;
  final monitor = tunnel?.runtime.monitor;
  final owner = monitor?.routeAuthoritySource;
  if (owner == null || owner.profileId != profile.id) return null;
  final plan = monitor?.adaptiveRoutePlan;
  return (
    ownerEpoch: owner.ownerEpoch,
    artifactSha256: owner.artifactSha256,
    identity: plan?.profileId == profile.id &&
            plan?.profileContentSha256 == profile.contentSha256
        ? plan?.catalogIdentitySha256
        : null,
  );
}

class DailyMatchCard extends StatefulWidget {
  const DailyMatchCard(
      {super.key,
      required this.profile,
      required this.target,
      required this.revision,
      required this.client,
      required this.source,
      required this.current,
      required this.open,
      this.catalog,
      this.observationRevision,
      this.onResolved,
      this.event,
      this.scoped});
  final ProfileView profile;
  final TargetIdentityView target;
  final TargetRawEventView? event;
  final pb.RuntimeEnhancementTargetCacheEntry? scoped;
  final DailyMatchCatalog? catalog;
  final String? observationRevision;
  final String revision;
  final EnhancementGrantClientPort client;
  final Future<({RuntimeConfigView config, TunnelStatusView tunnel})> Function()
      source;
  final bool Function() current;
  final ValueChanged<DailyRuleHint> open;
  final void Function(String catalog, pb.EnhancementGrantRuleChoice rule)?
      onResolved;

  /// Prefer the newest attributable visit. An archived binding ordinal is not
  /// a native rule index; resolve it against actual rule choices before use.
  ({
    String adapter,
    String fingerprint,
    int? index,
    int? ordinal,
    String kind,
    String catalogIdentity,
  })? get _recorded {
    final e = event, entry = scoped, src = entry?.source;
    final eventMs = int.tryParse(e?.observedUnixNs ?? '') ?? 0;
    if (entry != null &&
        src != null &&
        src.configurationRevision == revision &&
        entry.target == enhancementCacheTarget(target) &&
        src.ruleSpace == 'main' &&
        src.ruleFingerprint.isNotEmpty &&
        src.originalAdapter.isNotEmpty &&
        (e == null || entry.observedAtUnixMs.toInt() >= eventMs ~/ 1000000)) {
      return (
        adapter: src.originalAdapter,
        fingerprint: src.ruleFingerprint,
        index: null,
        ordinal: src.bindingOrdinal,
        kind: '',
        catalogIdentity: src.catalogIdentitySha256,
      );
    }
    if (e != null &&
        e.ruleSpace == 'main' &&
        e.ruleFingerprint.isNotEmpty &&
        e.ruleIndexKnown &&
        e.ruleIndex != null &&
        e.originalAdapter.isNotEmpty) {
      return (
        adapter: e.originalAdapter,
        fingerprint: e.ruleFingerprint,
        index: e.ruleIndex,
        ordinal: null,
        kind: e.ruleType,
        catalogIdentity: e.ruleProviderRevision,
      );
    }
    return null;
  }

  Object? get _matchedRuleIdentity {
    final recorded = _recorded;
    return recorded == null
        ? null
        : (
            recorded.adapter,
            recorded.fingerprint,
            recorded.index,
            recorded.ordinal,
            recorded.catalogIdentity
          );
  }

  @override
  State<DailyMatchCard> createState() => _DailyMatchCardState();
}

class _DailyMatchCardState extends State<DailyMatchCard>
    with AutomaticKeepAliveClientMixin {
  pb.EnhancementGrantRuleChoice? matched;
  bool eligible = false;
  ({
    pb.EnhancementGrantRuleChoice rule,
    String catalog,
    bool eligible
  })? _lastResolved;
  int _readGeneration = 0;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _read();
  }

  @override
  void didUpdateWidget(DailyMatchCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    final identityChanged = oldWidget.profile.id != widget.profile.id ||
        oldWidget.profile.contentSha256 != widget.profile.contentSha256 ||
        oldWidget.target != widget.target ||
        oldWidget.revision != widget.revision ||
        oldWidget.catalog != widget.catalog ||
        oldWidget.client != widget.client ||
        oldWidget._matchedRuleIdentity != widget._matchedRuleIdentity;
    if (identityChanged) _lastResolved = null;
    if (identityChanged ||
        widget._matchedRuleIdentity == null &&
            oldWidget.observationRevision != widget.observationRevision) {
      matched = null;
      eligible = false;
      _read();
    }
  }

  Future<void> _read() async {
    final w = widget;
    final generation = ++_readGeneration;
    final known = w._recorded;
    bool current() =>
        mounted && generation == _readGeneration && widget.current();
    if (!current()) return;
    for (var attempt = 0; attempt < 2; attempt++) {
      try {
        final s = await w.source();
        if (!current() ||
            s.config.profileId != w.profile.id ||
            s.config.configurationRevision != w.revision ||
            s.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
            !canVerifyObservedTarget(w.target,
                observedQuic:
                    recordedQUIC(w.scoped?.datagramAttempts ?? const [])) ||
            w.target.protocol == 'udp' && known == null) {
          return;
        }
        final owner = s.tunnel.runtime.monitor?.routeAuthoritySource;
        if (owner == null || owner.profileId != w.profile.id) return;
        if (w.catalog != null &&
            w.catalog != dailyMatchCatalog(s.tunnel, w.profile)) {
          return;
        }
        final q = pb.ReadEnhancementGrantChoicesRequest(
            profileId: w.profile.id,
            expectedConfigurationRevision: w.revision,
            expectedStateVersion: common.StateVersion(
                lineage: s.config.stateVersion.lineage,
                generation: Int64(s.config.stateVersion.generation)),
            expectedArtifactSha256: owner.artifactSha256,
            expectedOwnerEpoch: owner.ownerEpoch,
            limit: 128);
        final target = enhancementCacheTarget(w.target);
        pb.EnhancementGrantRuleChoice? observed;
        String? observationCatalog;
        if (known == null) {
          final obs = await w.client.choices(q.deepCopy()
            ..kind = pb
                .EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
            ..target = target);
          if (!current() ||
              obs.nextOffset != obs.totalChoices ||
              w.catalog?.identity != null &&
                  w.catalog!.identity != obs.catalogIdentitySha256) {
            return;
          }
          final now = DateTime.now().millisecondsSinceEpoch;
          final live = obs.targets
              .where((r) =>
                  r.target == target &&
                  r.issuedAtUnixMs.toInt() <= now &&
                  r.validUntilUnixMs.toInt() > now)
              .toList()
            ..sort((a, b) => b.issuedAtUnixMs.compareTo(a.issuedAtUnixMs));
          if (live.isEmpty ||
              live.any((r) =>
                  r.issuedAtUnixMs == live.first.issuedAtUnixMs &&
                  r.rule != live.first.rule)) {
            return;
          }
          observed = live.first.rule;
          observationCatalog = obs.catalogIdentitySha256;
          final previous = _lastResolved;
          if (previous != null &&
              previous.catalog == observationCatalog &&
              previous.rule == observed) {
            setState(() {
              matched = previous.rule;
              eligible = previous.eligible;
            });
            return;
          }
        }
        List<pb.EnhancementGrantRuleChoice> all = [];
        final page = await ordinaryTrafficRulePage(w.client, q, current,
            onRules: (r) => all = r);
        if (!current() ||
            page == null ||
            w.catalog?.identity != null &&
                w.catalog!.identity != page.catalogIdentitySha256 ||
            observationCatalog != null &&
                observationCatalog != page.catalogIdentitySha256) {
          return;
        }
        final row = all
            .where((r) => known == null
                ? r == observed
                : r.ruleSpace == 'main' &&
                    r.ruleFingerprint == known.fingerprint &&
                    r.originalAdapter == known.adapter &&
                    (known.ordinal == null ||
                        r.bindingOrdinal == known.ordinal) &&
                    (known.index == null || r.ruleIndex == known.index))
            .singleOrNull;
        if (row == null || !row.descriptorKnown) return;
        final fallback = page.rules
            .where(
                (r) => r.ruleSpace == 'main' && r.kind.toUpperCase() == 'MATCH')
            .single;
        setState(() {
          matched = row;
          eligible = selectableDailyRule(row, fallback) || row == fallback;
          _lastResolved = (
            rule: row,
            catalog: page.catalogIdentitySha256,
            eligible: eligible
          );
        });
        w.onResolved?.call(page.catalogIdentitySha256, row);
        return;
      } on NetPilotControlV1Exception catch (e) {
        if (!current() ||
            attempt != 0 ||
            e.code != common.ErrorCode.ERROR_CODE_CONFLICT) {
          return;
        }
      } catch (_) {
        return;
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    String t(String a, String b) => targetText(context, a, b);
    final r = matched,
        e = widget.event,
        k = widget._recorded,
        entry = widget.scoped;
    if (r == null && k == null) return const SizedBox.shrink();
    final adapter = r?.originalAdapter ?? k!.adapter;
    final symbol = r?.kind ?? k?.kind ?? '';
    final title = symbol.isEmpty
        ? ''
        : targetMatchedRuleTitle(context, symbol, r?.value ?? '');
    final returned = e != null &&
        e.dialOutcome == 'returned_connection' &&
        e.actualAdapter.isNotEmpty &&
        e.ruleFingerprint == (r?.ruleFingerprint ?? k?.fingerprint);
    final paths = entry?.transfer.paths.map((p) => p.direction).toSet() ?? {};
    return Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: ExperienceSection(
            radius: NetPilotRadii.hero,
            padding: const EdgeInsets.all(14),
            child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(t('原配置匹配', 'Configured rule'),
                      style: Theme.of(context).textTheme.titleMedium),
                  Text(title.isEmpty
                      ? t('访问记录中的原出口是「$adapter」。',
                          'This visit’s configured exit was $adapter.')
                      : t('这次访问命中 $title，配置指定「$adapter」。',
                          'This visit matched $title. The configured exit was $adapter.')),
                  if (returned)
                    Text(t('这次连接实际使用「${e.actualAdapter}」。',
                        'This connection used ${e.actualAdapter}.')),
                  if (widget.target.protocol == 'tcp' &&
                      adapter != 'DIRECT' &&
                      !paths.contains('direct'))
                    Text(t('这份记录里还没有可比较的直连传输。',
                        'This record has no comparable direct transfer yet.')),
                  if (r != null && eligible && widget.current())
                    TextButton(
                        onPressed: () {
                          if (!widget.current()) return;
                          widget.open(DailyRuleHint(r.ruleSpace, r.ruleIndex,
                              r.ruleFingerprint, r.originalAdapter));
                        },
                        child: Text(t('查看这条规则的选路范围',
                            'Review this rule’s routing scope'))),
                  if (symbol.isNotEmpty)
                    ExpansionTile(
                      tilePadding: EdgeInsets.zero,
                      title: Text(context.t.technicalDetails),
                      children: [
                        SelectableText([
                          symbol,
                          if (r != null && r.value.isNotEmpty) r.value
                        ].join(' '))
                      ],
                    ),
                ])));
  }
}
