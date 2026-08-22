import 'dart:async';

import 'package:flutter/material.dart';

import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// Historical matching facts with a bounded, live-source explanation. Reading
/// this card never probes a target, edits a rule or grants repair permission.
class VerificationRuleExplanationCard extends StatefulWidget {
  const VerificationRuleExplanationCard({
    super.key,
    required this.explanation,
    required this.currentOwner,
  });

  final pb.RuntimeTargetRuleExplanation explanation;
  final bool currentOwner;

  @override
  State<VerificationRuleExplanationCard> createState() =>
      _VerificationRuleExplanationCardState();
}

class _VerificationRuleExplanationCardState
    extends State<VerificationRuleExplanationCard> {
  Timer? _expiry;
  bool _expired = false;

  @override
  void initState() {
    super.initState();
    _scheduleExpiry();
  }

  @override
  void didUpdateWidget(VerificationRuleExplanationCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.explanation.validUntilUnixMs !=
        widget.explanation.validUntilUnixMs) {
      _scheduleExpiry();
    }
  }

  void _scheduleExpiry() {
    _expiry?.cancel();
    final remaining = widget.explanation.validUntilUnixMs.toInt() -
        DateTime.now().millisecondsSinceEpoch;
    _expired = remaining <= 0;
    if (!_expired) {
      _expiry = Timer(Duration(milliseconds: remaining.clamp(0, 120000)), () {
        if (mounted) setState(() => _expired = true);
      });
    }
  }

  @override
  void dispose() {
    _expiry?.cancel();
    super.dispose();
  }

  String text(String zh, String en) => targetText(context, zh, en);
  String path(String value) => value == 'DIRECT' ? text('直连', 'Direct') : value;

  @override
  Widget build(BuildContext context) {
    final value = widget.explanation;
    final available = widget.currentOwner &&
        value.status == 'available' &&
        !_expired &&
        value.validUntilUnixMs.toInt() > DateTime.now().millisecondsSinceEpoch;
    final matches = value.later.where((row) =>
        row.predicateResult == 'matches' && row.path != value.originalPath);
    final later = available && matches.isNotEmpty ? matches.first : null;
    return ExperienceSection(
      key: const Key('verification-rule-explanation'),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(text('规则如何影响这次访问', 'How rules affected this check'),
                style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 12),
            if (!available)
              Text(value.reasonCode == 'rule_context_unavailable'
                  ? text('这次规则的条件暂时无法完整解释，不能据此判断后面的规则。',
                      'This rule context cannot be explained reliably. Later rules remain unconfirmed.')
                  : text('配置、网络或有效期已变化，这次规则解释已失效。',
                      'The configuration, network or validity window changed. This explanation is no longer current.'))
            else ...[
              Text(text(
                  '本次验证先命中第 ${value.matchedIndex + 1} 条规则，原出口为${path(value.originalPath)}。',
                  'This check first matched rule ${value.matchedIndex + 1}, selecting ${path(value.originalPath)}.')),
              const SizedBox(height: 8),
              Text(later != null
                  ? text(
                      '后面的第 ${later.index + 1} 条规则也符合这个目标（${path(later.path)}），但本次没有执行。',
                      'Later rule ${later.index + 1} also fits this target (${path(later.path)}), but was not executed.')
                  : !value.complete
                      ? text('后续规则中有无法判断的条件，分析在该处停止。',
                          'An unknown condition stopped analysis of later rules.')
                      : value.rowsTruncated
                          ? text('这里只展示部分后续规则，尚不能从这些行解释其他出口。',
                              'Only some later rules are shown; these rows do not explain another outlet.')
                          : text('这次未发现可解释为其他出口的后续规则。',
                              'No later rule in this explanation points to a different outlet.')),
              const SizedBox(height: 8),
              Text(text('这是同一版本规则的顺序说明。换路是否有效，仍以访问验证为准。',
                  'This explains rule order from the same snapshot. Access checks determine whether another path works.')),
              ExpansionTile(
                tilePadding: EdgeInsets.zero,
                title: Text(text('查看规则顺序', 'View rule order')),
                children: [
                  for (final row in value.later)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: Align(
                        alignment: Alignment.centerLeft,
                        child: Text(text(
                            '第 ${row.index + 1} 条 · ${path(row.path)}\n${_predicate(row.predicateResult)} · 未执行',
                            'Rule ${row.index + 1} · ${path(row.path)}\n${_predicate(row.predicateResult)} · Not executed')),
                      ),
                    ),
                  if (!value.complete)
                    Text(text('遇到未知条件，未继续推断。',
                        'Analysis stops at an unknown condition.')),
                  if (value.rowsTruncated)
                    Text(text('显示上限为 16 条；其余规则未在此展示。',
                        'Up to 16 rows are shown; more rules are omitted.')),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  String _predicate(String value) => switch (value) {
        'matches' => text('条件符合', 'Predicate fits'),
        'does_not_match' => text('条件不符合', 'Predicate does not fit'),
        _ => text('条件未知', 'Predicate unknown'),
      };
}
