import 'package:flutter/material.dart';

import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// Evidence is already scoped by the caller. Every suggested action is navigation.
class TargetDiagnosisCard extends StatelessWidget {
  const TargetDiagnosisCard({
    super.key,
    required this.outcome,
    this.exitPath,
    this.routeEvidence,
    this.throughput,
    this.latencyMs,
    this.verified = false,
    this.checkScope,
    this.scopeLabel,
    this.checkRules,
    this.reviewRouting,
    this.openRecords,
    this.copyTarget,
    this.enabled = true,
    this.scopeKey,
    this.checkKey,
    this.routingKey,
    this.routingLabel,
    this.recordsKey,
    this.recordsLabel,
  });

  final Widget outcome;
  final String? exitPath, throughput, scopeLabel, routeEvidence;
  final int? latencyMs;
  final bool verified, enabled;
  final VoidCallback? checkScope,
      checkRules,
      reviewRouting,
      openRecords,
      copyTarget;
  final Key? scopeKey, checkKey, routingKey, recordsKey;
  final String? routingLabel, recordsLabel;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final (action, label, icon, key) =
        switch ((checkScope, verified, checkRules, reviewRouting)) {
      (final scope?, _, _, _) => (
          scope,
          scopeLabel ?? text('检查此应用的 VPN 范围', 'Check this app’s VPN scope'),
          Icons.apps_outlined,
          scopeKey
        ),
      (_, false, final check?, _) => (
          check,
          text('按当前规则复查', 'Check under current rules'),
          Icons.fact_check_outlined,
          checkKey
        ),
      (_, _, _, final routing?) => (
          routing,
          routingLabel ?? text('查看自动换线', 'Review automatic rerouting'),
          Icons.alt_route,
          routingKey
        ),
      (_, _, final check?, _) => (
          check,
          text('按当前规则复查', 'Check under current rules'),
          Icons.fact_check_outlined,
          checkKey
        ),
      _ when openRecords != null => (
          openRecords,
          recordsLabel ?? text('查看诊断记录', 'View diagnostic records'),
          Icons.manage_search,
          recordsKey
        ),
      _ => (
          copyTarget,
          text('复制目标', 'Copy target'),
          Icons.copy_rounded,
          const Key('target-copy-endpoint')
        ),
    };
    final path = exitPath;
    final latency = latencyMs;
    final rate = throughput;
    return ExperienceSection(
      key: const Key('target-diagnosis'),
      padding: const EdgeInsets.all(12),
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 6,
          children: [
            if (routeEvidence case final evidence?)
              Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Icon(Icons.alt_route_rounded,
                    size: 19, color: Theme.of(context).colorScheme.primary),
                const SizedBox(width: 8),
                Expanded(
                    child: Text(evidence,
                        key: const Key('target-route-evidence'),
                        style: Theme.of(context).textTheme.titleSmall?.copyWith(
                            color: Theme.of(context).colorScheme.primary,
                            height: 1.38))),
              ])
            else
              Text(text('诊断结论与建议下一步', 'Diagnosis & next step'),
                  style: Theme.of(context).textTheme.titleSmall),
            outcome,
            Text(path == null || path.isEmpty
                ? text('未记录实际出口', 'Actual exit unknown')
                : text('实际出口 · $path', 'Actual exit · $path')),
            if (routeEvidence != null && rate != null)
              Text(text('传输速率 $rate', 'Transfer rate $rate'),
                  style: Theme.of(context).textTheme.bodySmall)
            else if (routeEvidence == null)
              Text(
                  [
                    latency == null
                        ? text('无探测延迟数据', 'No probe latency')
                        : text('探测延迟 $latency ms', 'Probe latency $latency ms'),
                    rate == null
                        ? text('无实测速率', 'No measured transfer rate')
                        : text('连接实测速率 $rate', 'Measured transfer rate $rate')
                  ].join(' · '),
                  style: Theme.of(context).textTheme.bodySmall),
            if (action != null)
              FilledButton.icon(
                  key: key,
                  onPressed: enabled ? action : null,
                  style: FilledButton.styleFrom(
                      minimumSize: const Size(48, 48),
                      visualDensity: VisualDensity.standard),
                  icon: Icon(icon, size: 18),
                  label: Text(label)),
          ]),
    );
  }
}
