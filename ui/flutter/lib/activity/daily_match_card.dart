import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../rules/ordinary_traffic_scope.dart';
import 'target_evidence_presentation.dart';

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
      this.event,
      this.scoped});
  final ProfileView profile;
  final TargetIdentityView target;
  final TargetRawEventView? event;
  final pb.RuntimeEnhancementTargetCacheEntry? scoped;
  final String revision;
  final EnhancementGrantClientPort client;
  final Future<({RuntimeConfigView config, TunnelStatusView tunnel})> Function()
      source;
  final bool Function() current;
  final ValueChanged<DailyRuleHint> open;
  @override
  State<DailyMatchCard> createState() => _DailyMatchCardState();
}

class _DailyMatchCardState extends State<DailyMatchCard> {
  pb.EnhancementGrantRuleChoice? matched;
  bool eligible = false;
  @override
  void initState() {
    super.initState();
    _read();
  }

  /// Prefer the newest attributable visit. An archived binding ordinal is not
  /// a native rule index; resolve it against actual rule choices before use.
  ({String adapter, String fingerprint, int? index, int? ordinal, String kind})?
      get recorded {
    final w = widget, e = w.event, entry = w.scoped, src = entry?.source;
    final eventMs = int.tryParse(e?.observedUnixNs ?? '') ?? 0;
    if (entry != null &&
        src != null &&
        src.configurationRevision == w.revision &&
        entry.target == enhancementCacheTarget(w.target) &&
        src.ruleSpace == 'main' &&
        src.ruleFingerprint.isNotEmpty &&
        src.originalAdapter.isNotEmpty &&
        (e == null || entry.observedAtUnixMs.toInt() >= eventMs ~/ 1000000)) {
      return (
        adapter: src.originalAdapter,
        fingerprint: src.ruleFingerprint,
        index: null,
        ordinal: src.bindingOrdinal,
        kind: ''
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
        kind: e.ruleType
      );
    }
    return null;
  }

  Future<void> _read() async {
    final w = widget;
    for (var attempt = 0; attempt < 2; attempt++) {
      try {
        final s = await w.source();
        if (!mounted ||
            !w.current() ||
            s.config.profileId != w.profile.id ||
            s.config.configurationRevision != w.revision ||
            s.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
            w.target.protocol != 'tcp') {
          return;
        }
        final owner = s.tunnel.runtime.monitor?.routeAuthoritySource;
        if (owner == null || owner.profileId != w.profile.id) return;
        final q = pb.ReadEnhancementGrantChoicesRequest(
            profileId: w.profile.id,
            expectedConfigurationRevision: w.revision,
            expectedStateVersion: common.StateVersion(
                lineage: s.config.stateVersion.lineage,
                generation: Int64(s.config.stateVersion.generation)),
            expectedArtifactSha256: owner.artifactSha256,
            expectedOwnerEpoch: owner.ownerEpoch,
            limit: 128);
        final known = recorded;
        pb.EnhancementGrantRuleChoice? observed;
        String? observationCatalog;
        if (known == null) {
          final obs = await w.client.choices(q.deepCopy()
            ..kind = pb
                .EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
            ..target = enhancementCacheTarget(w.target));
          if (!mounted || !w.current() || obs.nextOffset != obs.totalChoices) {
            return;
          }
          final now = DateTime.now().millisecondsSinceEpoch;
          final live = obs.targets
              .where((r) =>
                  r.target == enhancementCacheTarget(w.target) &&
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
        }
        List<pb.EnhancementGrantRuleChoice> all = [];
        final page = await ordinaryTrafficRulePage(
            w.client, q, () => mounted && w.current(),
            onRules: (r) => all = r);
        if (!mounted ||
            !w.current() ||
            page == null ||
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
        });
        return;
      } on NetPilotControlV1Exception catch (e) {
        if (!mounted ||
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
    String t(String a, String b) => targetText(context, a, b);
    final r = matched, e = widget.event, k = recorded, entry = widget.scoped;
    if (r == null && k == null) return const SizedBox.shrink();
    final adapter = r?.originalAdapter ?? k!.adapter;
    final symbol = r?.kind ?? k?.kind ?? '';
    final title = symbol.toUpperCase() == 'MATCH'
        ? t('默认规则', 'the default rule')
        : [symbol, r?.value ?? ''].where((s) => s.isNotEmpty).join(' ');
    final returned = e != null &&
        e.dialOutcome == 'returned_connection' &&
        e.actualAdapter.isNotEmpty &&
        e.ruleFingerprint == (r?.ruleFingerprint ?? k?.fingerprint);
    final paths = entry?.transfer.paths.map((p) => p.direction).toSet() ?? {};
    return Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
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
          if (adapter != 'DIRECT' && !paths.contains('direct'))
            Text(t('这份记录里还没有可比较的直连传输。',
                'This record has no comparable direct transfer yet.')),
          if (r != null && eligible && widget.current())
            TextButton(
                onPressed: () => widget.open(DailyRuleHint(r.ruleSpace,
                    r.ruleIndex, r.ruleFingerprint, r.originalAdapter)),
                child:
                    Text(t('查看这条规则的选路范围', 'Review this rule’s routing scope')))
        ]));
  }
}
