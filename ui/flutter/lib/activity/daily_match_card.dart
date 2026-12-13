import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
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
      this.fallback,
      this.event,
      this.scoped});
  final ProfileView profile;
  final TargetIdentityView target;
  final TargetRawEventView? event;
  final pb.RuntimeEnhancementTargetCacheEntry? scoped;
  final DailyMatchCatalog? catalog;
  final String revision;
  final EnhancementGrantClientPort client;
  final Future<({RuntimeConfigView config, TunnelStatusView tunnel})> Function()
      source;
  final bool Function() current;
  final ValueChanged<DailyRuleHint> open;

  /// Shown when the record has an original rule but no resolvable descriptor.
  final Widget? fallback;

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
    if (identityChanged) {
      matched = null;
      eligible = false;
      _read();
    }
  }

  Future<void> _read() async {
    final w = widget;
    final generation = ++_readGeneration;
    final known = w._recorded;
    // A newer rule for the same host is not evidence about this visit.
    // Without its own binding, show only the historical description.
    if (known == null) return;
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
                    recordedQUIC(w.scoped?.datagramAttempts ?? const []))) {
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
        List<pb.EnhancementGrantRuleChoice> all = [];
        final page = await ordinaryTrafficRulePage(w.client, q, current,
            onRules: (r) => all = r);
        if (!current() ||
            page == null ||
            w.catalog?.identity != null &&
                w.catalog!.identity != page.catalogIdentitySha256 ||
            known.ordinal != null &&
                known.catalogIdentity.isNotEmpty &&
                known.catalogIdentity != page.catalogIdentitySha256) {
          return;
        }
        final row = all
            .where((r) =>
                r.ruleSpace == 'main' &&
                r.ruleFingerprint == known.fingerprint &&
                r.originalAdapter == known.adapter &&
                (known.ordinal == null || r.bindingOrdinal == known.ordinal) &&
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
    final row = matched;
    final binding = widget._recorded;
    final kind = row?.kind ?? binding?.kind ?? '';
    if (kind.isEmpty) return widget.fallback ?? const SizedBox.shrink();
    final generation = _readGeneration;
    return MatchedRuleLine(
      title: targetMatchedRuleTitle(context, kind, row?.value ?? ''),
      onReview: row == null || !eligible || !widget.current()
          ? null
          : () {
              if (!mounted ||
                  generation != _readGeneration ||
                  !widget.current() ||
                  matched != row ||
                  !eligible) {
                return;
              }
              widget.open(DailyRuleHint(row.ruleSpace, row.ruleIndex,
                  row.ruleFingerprint, row.originalAdapter));
            },
    );
  }
}

/// A readable rule name and its single action, directly below the exit pair.
class MatchedRuleLine extends StatelessWidget {
  const MatchedRuleLine({super.key, required this.title, this.onReview});
  final String title;
  final VoidCallback? onReview;

  @override
  Widget build(BuildContext context) {
    String t(String zh, String en) => targetText(context, zh, en);
    final label = Row(
      children: [
        const Icon(Icons.rule_rounded,
            color: NetPilotTheme.graphMuted, size: 18),
        const SizedBox(width: 8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(t('命中规则', 'Matched rule'),
                  style: Theme.of(context)
                      .textTheme
                      .labelSmall
                      ?.copyWith(color: NetPilotTheme.graphMuted)),
              Text(title,
                  style: Theme.of(context).textTheme.labelLarge?.copyWith(
                      fontWeight: FontWeight.w700, color: NetPilotTheme.ink)),
            ],
          ),
        ),
      ],
    );
    return LayoutBuilder(builder: (context, constraints) {
      final review = TextButton.icon(
        key: const Key('target-review-rule'),
        onPressed: onReview,
        iconAlignment: IconAlignment.end,
        icon: const Icon(Icons.chevron_right_rounded, size: 17),
        label: Text(t('选路范围', 'Routing scope')),
        style: TextButton.styleFrom(
          minimumSize: const Size(48, 44),
          padding: const EdgeInsets.symmetric(horizontal: 6),
        ),
      );
      if (onReview == null) {
        return Padding(
            padding: const EdgeInsets.symmetric(vertical: 6), child: label);
      }
      if (constraints.maxWidth <
          290 * MediaQuery.textScalerOf(context).scale(1)) {
        return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [label, review]);
      }
      return Row(children: [Expanded(child: label), review]);
    });
  }
}
